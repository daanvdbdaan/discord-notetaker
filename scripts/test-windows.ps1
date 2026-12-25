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
$info = New-Object System.Diagnostics.ProcessStartInfo "$root\discord-notetaker.exe"
$info.UseShellExecute = $false
$info.RedirectStandardInput = $true
$info.RedirectStandardOutput = $true
$info.RedirectStandardError = $true
$p = [System.Diagnostics.Process]::Start($info)
$err = $p.StandardError.ReadToEndAsync()
if (-not $p.WaitForExit(30000)) { $p.Kill(); throw 'The program kept running with a wrong token' }
if ($err.Result -notmatch 'Whisper transcriber initialized') { Write-Host $err.Result; throw 'The program did not find Whisper' }
if ($err.Result -notmatch 'Error connecting to Discord') { Write-Host $err.Result; throw 'Expected Discord to refuse the made-up token' }
Write-Host 'Everything works.' -ForegroundColor Green
