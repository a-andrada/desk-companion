# Makes a sound file for every text in voice-lines/lines.json that has none yet, with
# the voice Windows already has. Quick, and nothing to install.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Speech
$speaker = New-Object System.Speech.Synthesis.SpeechSynthesizer
$lines = Join-Path (Split-Path $PSScriptRoot) 'voice-lines'
$kinds = Get-Content "$lines\lines.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$made = 0
foreach ($kind in $kinds.PSObject.Properties) {
  $folder = Join-Path $lines $kind.Name
  [void](New-Item -ItemType Directory -Force $folder)
  $number = 0
  foreach ($text in $kind.Value.lines) {
    $number++
    $file = Join-Path $folder ('{0:00}.wav' -f $number)
    if (Test-Path $file) { continue }
    $speaker.SetOutputToWaveFile($file)
    $speaker.Speak($text)
    $speaker.SetOutputToNull()
    $made++
  }
}
"Made $made sound files."
