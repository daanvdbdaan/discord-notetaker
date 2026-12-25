# Connects Discord Notetaker to Claude Desktop. Safe to run again, for example after an update.
param([switch]$SkipTest, [string[]]$ConfigDirs)
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
$exe = Join-Path $root 'discord-notetaker.exe'
$utf8 = New-Object System.Text.UTF8Encoding($false)
$prompt = 'Follow my Discord call live. Use the discord-notetaker skill if you have it. Otherwise find the discord-notetaker tools and call wait_for_speech with fromStart true, then again and again with the cursor until CALL ENDED. Carry out requests from OWNER right away, answer every MESSAGE from OWNER with reply_in_discord, ask me before you send, buy or delete anything, and write the meeting notes as an artifact afterwards.'

# Fixed versions with their checksums, so nobody can swap the downloads
$modelUrl = 'https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small-q5_1.bin'
$modelHash = 'ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb'
$ffmpegUrl = 'https://files.pythonhosted.org/packages/d9/07/73b19acba7237928a8199c5526d9370b842bf51db457c4cbe835d7d2b9cd/imageio_ffmpeg-0.8.2-py3-none-win_amd64.whl'
$ffmpegHash = '3256173f3f8bffd7df12227c68adf68025edb1832273a9530688a7bb1ed8edec'

function Test-Hash($file, $hash) { (Test-Path $file) -and ((Get-FileHash $file -Algorithm SHA256).Hash -eq $hash) }
function Say($t) { Write-Host ''; Write-Host $t -ForegroundColor Cyan }

try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    $ProgressPreference = 'SilentlyContinue'
    foreach ($d in 'bin', 'models', 'exports', 'transcripts') { New-Item -ItemType Directory -Force (Join-Path $root $d) | Out-Null }

    Say '1 of 4. Downloading speech recognition, about 230 MB'
    $model = Join-Path (Join-Path $root 'models') 'ggml-small-q5_1.bin'
    if (-not (Test-Hash $model $modelHash)) {
        Invoke-WebRequest $modelUrl -OutFile $model -UseBasicParsing
        if (-not (Test-Hash $model $modelHash)) { throw 'The speech model arrived damaged. Run this script again.' }
    }
    $ffmpeg = Join-Path (Join-Path $root 'bin') 'ffmpeg.exe'
    if (-not (Test-Hash $ffmpeg $ffmpegHash)) {
        $zip = Join-Path $root 'ffmpeg-download.zip'
        Invoke-WebRequest $ffmpegUrl -OutFile $zip -UseBasicParsing
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $archive = [IO.Compression.ZipFile]::OpenRead($zip)
        try {
            $entry = $archive.Entries | Where-Object { $_.FullName -like '*ffmpeg-win*.exe' } | Select-Object -First 1
            [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $ffmpeg, $true)
        } finally { $archive.Dispose() }
        Remove-Item $zip
        if (-not (Test-Hash $ffmpeg $ffmpegHash)) { throw 'ffmpeg arrived damaged. Run this script again.' }
    }

    Say '2 of 4. Your Discord details'
    $envFile = Join-Path $root '.env'
    if ((Test-Path $envFile) -and (Read-Host 'Details already saved. Press Enter to keep them, or type n to replace them') -ne 'n') {
        Write-Host 'Kept the saved details.'
    } else {
        $sec = Read-Host 'Paste the bot token and press Enter (it stays hidden)' -AsSecureString
        $token = (New-Object System.Net.NetworkCredential('', $sec)).Password.Trim()
        $user = (Read-Host 'Paste your Discord user ID and press Enter').Trim()
        if ($token.Split('.').Count -ne 3) { throw 'This does not look like a bot token. A token has three parts separated by dots.' }
        if ($user -notmatch '^\d{15,21}$') { throw 'A user ID has 15 to 21 digits.' }
        $suggested = (Get-Culture).TwoLetterISOLanguageName
        $language = (Read-Host "Language you speak in calls, such as en, nl, de or auto. Press Enter for $suggested").Trim().ToLower()
        if (-not $language) { $language = $suggested }
        if ($language -notmatch '^([a-z]{2,3}|auto)$') { throw 'Use a language code such as en, or auto.' }
        $threads = [Math]::Max(2, [Math]::Min(8, [int]([Environment]::ProcessorCount / 2)))
        $lines = @("DISCORD_TOKEN=$token", "DISCORD_USER_ID=$user", 'TRANSCRIBER_TYPE=whisper', 'WHISPER_USE_GPU=false',
            'WHISPER_MODEL_PATH=models/ggml-small-q5_1.bin', "WHISPER_LANGUAGE=$language", "WHISPER_THREADS=$threads",
            'AUTO_FOLLOW=true', 'TRANSCRIPT_DIR=transcripts', "NEW_CALL_PROMPT=`"$prompt`"")
        [IO.File]::WriteAllText($envFile, ($lines -join "`n") + "`n", $utf8)
    }

    if (-not $SkipTest) {
        Say '3 of 4. Testing the connection to Discord, 10 seconds'
        $info = New-Object System.Diagnostics.ProcessStartInfo $exe
        $info.UseShellExecute = $false
        $info.RedirectStandardInput = $true
        $info.RedirectStandardOutput = $true
        $info.RedirectStandardError = $true
        $p = [System.Diagnostics.Process]::Start($info)
        $out = $p.StandardOutput.ReadToEndAsync()
        $err = $p.StandardError.ReadToEndAsync()
        Start-Sleep -Seconds 10
        # The bot stops by itself when its input closes
        try { $p.StandardInput.Close() } catch { }
        if (-not $p.WaitForExit(10000)) { $p.Kill(); $p.WaitForExit() }
        $log = $err.Result
        if ($log -notmatch 'Connected to Discord') {
            Write-Host $log
            throw 'The bot could not connect. Run this script again and type n to enter the token again.'
        }
        Write-Host 'The bot connects to Discord.' -ForegroundColor Green
    }

    Say '4 of 4. Setting up Claude Desktop'
    if (-not $ConfigDirs) {
        $ConfigDirs = @(Join-Path $env:APPDATA 'Claude')
        # Installations from the Microsoft package read their own copy
        Get-ChildItem (Join-Path $env:LOCALAPPDATA 'Packages') -Directory -Filter 'Claude_*' -ErrorAction SilentlyContinue |
            ForEach-Object { $ConfigDirs += Join-Path $_.FullName 'LocalCache\Roaming\Claude' }
    }
    $server = [pscustomobject]@{ command = $exe; args = @() }
    $done = 0
    foreach ($dir in $ConfigDirs) {
        if (-not (Test-Path $dir)) { continue }
        $file = Join-Path $dir 'claude_desktop_config.json'
        $cfg = $null
        if (Test-Path $file) {
            $text = [IO.File]::ReadAllText($file)
            if ($text.Trim()) {
                $cfg = $text | ConvertFrom-Json
                Copy-Item $file "$file.backup-$(Get-Date -Format yyyyMMdd-HHmmss)"
            }
        }
        if ($null -eq $cfg) { $cfg = New-Object psobject }
        if (-not $cfg.PSObject.Properties['mcpServers']) { $cfg | Add-Member NoteProperty mcpServers (New-Object psobject) }
        $cfg.mcpServers | Add-Member NoteProperty 'discord-notetaker' $server -Force
        [IO.File]::WriteAllText($file, ($cfg | ConvertTo-Json -Depth 50), $utf8)
        Write-Host "Updated: $file"
        $done++
    }
    if (-not $done) { throw 'No Claude Desktop settings found. Install Claude Desktop, open it once and run this script again.' }
    [IO.File]::WriteAllText((Join-Path $root 'installed.txt'), (Get-Date -Format s), $utf8)
    Write-Host ''
    Write-Host 'Done. Quit Claude Desktop completely from the system tray and open it again.' -ForegroundColor Green
} catch {
    Write-Host ''
    Write-Host "Stopped. $($_.Exception.Message)" -ForegroundColor Red
}
