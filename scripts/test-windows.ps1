# Installs the package on Windows without a Discord account and checks that it works.
param([Parameter(Mandatory)][string]$Zip)
$ErrorActionPreference = 'Stop'

$work = Join-Path $env:TEMP 'discord notetaker test' # A space, as in many user names
Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
Expand-Archive $Zip $work
$root = Join-Path $work 'discord-notetaker'
$config = Join-Path $work 'config'
New-Item -ItemType Directory $config | Out-Null
$other = '{"globalShortcut":"Ctrl+Space","mcpServers":{"other":{"command":"npx","args":["x"]}}}'
[IO.File]::WriteAllText("$config\claude_desktop_config.json", $other)

$script:answers = '123456789012345678', 'en'
$script:next = 0
function Read-Host($Prompt, [switch]$AsSecureString) {
    if ($AsSecureString) { return ConvertTo-SecureString 'a.b.c' -AsPlainText -Force }
    $script:answers[$script:next++]
}
. "$root\setup.ps1" -SkipTest -ConfigDirs $config
if (-not (Test-Path "$root\installed.txt")) { throw 'The installer did not finish' }

$settings = Get-Content "$config\claude_desktop_config.json" -Raw | ConvertFrom-Json
if ($settings.mcpServers.'discord-notetaker'.command -ne "$root\discord-notetaker.exe") { throw 'Claude does not know the bot' }
if ($settings.mcpServers.other.command -ne 'npx' -or $settings.globalShortcut -ne 'Ctrl+Space') { throw 'Existing settings were lost' }

Write-Host 'Speech recognition'
Add-Type -AssemblyName System.Speech
$voice = New-Object System.Speech.Synthesis.SpeechSynthesizer
$voice.SetOutputToWaveFile("$work\voice.wav")
$voice.Speak('Please make a spreadsheet with the budget for the holiday.')
$voice.Dispose()
$ErrorActionPreference = 'Continue'
cmd /c "`"$root\bin\ffmpeg.exe`" -loglevel error -i `"$work\voice.wav`" -ar 16000 -ac 1 -f wav - | `"$root\bin\whisper.exe`" -m `"$root\models\ggml-small-q5_1.bin`" -l en --no-timestamps -otxt - 2>nul > `"$work\text.txt`""
$ErrorActionPreference = 'Stop'
$text = Get-Content "$work\text.txt" -Raw
Write-Host "Heard: $text"
if ($text -notmatch 'spreadsheet' -or $text -notmatch 'budget') { throw 'Whisper did not understand the test sentence' }

Write-Host 'Program'
$ErrorActionPreference = 'Continue'
$log = (& "$root\discord-notetaker.exe" -check 2>&1 | ForEach-Object { "$_" }) -join "`n"
$ErrorActionPreference = 'Stop'
if ($log -notmatch 'Whisper transcriber initialized') { Write-Host $log; throw 'The program did not find Whisper' }
if ($log -notmatch 'Error connecting to Discord') { Write-Host $log; throw 'Expected Discord to refuse the made-up token' }

Write-Host 'Two clients share one bot'
function Start-Client {
    $info = New-Object System.Diagnostics.ProcessStartInfo "$root\discord-notetaker.exe"
    $info.UseShellExecute = $false
    $info.RedirectStandardInput = $true
    $info.RedirectStandardOutput = $true
    [System.Diagnostics.Process]::Start($info)
}
function Send-Line($client, $line) {
    # Windows PowerShell can put a byte order mark before the first line, so write plain bytes
    $bytes = [Text.Encoding]::ASCII.GetBytes("$line`n")
    $client.StandardInput.BaseStream.Write($bytes, 0, $bytes.Length)
    $client.StandardInput.BaseStream.Flush()
}
function Send-Request($client, $line) {
    Send-Line $client $line
    $answer = $client.StandardOutput.ReadLineAsync()
    if (-not $answer.Wait(30000)) { throw 'No answer from the bot' }
    $answer.Result
}
$hello = '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}'
$clients = (Start-Client), (Start-Client)
foreach ($client in $clients) {
    $answer = Send-Request $client $hello
    if ($answer -notmatch 'discord-notetaker') { throw "Unexpected answer: $answer" }
    Send-Line $client '{"jsonrpc":"2.0","method":"notifications/initialized"}'
}
$clients[0].Kill()
Start-Sleep -Seconds 1
$status = Send-Request $clients[1] '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_bot_status","arguments":{}}}'
if ($status -notmatch 'In Voice') { throw 'The second client lost the bot when the first one stopped' }
$bots = @(Get-CimInstance Win32_Process -Filter "Name='discord-notetaker.exe'" | Where-Object CommandLine -like '*-background*')
if ($bots.Count -ne 1) { throw "Expected one bot, found $($bots.Count)" }
$clients[1].StandardInput.BaseStream.Close()
Start-Sleep -Seconds 25
if (Get-Process discord-notetaker -ErrorAction SilentlyContinue) { throw 'The bot kept running without clients' }
Write-Host 'Everything works.' -ForegroundColor Green
