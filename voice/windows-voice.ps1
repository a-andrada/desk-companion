# Stand-in speaker: the voice Windows already has. Talks to the app over its input and
# output: one line in, "output file<TAB>text" as base64; one line out, OK or FAIL.
Add-Type -AssemblyName System.Speech
$speaker = New-Object System.Speech.Synthesis.SpeechSynthesizer
try { $speaker.SelectVoice('Microsoft Zira Desktop') } catch { }
[Console]::Out.WriteLine('READY')
while ($null -ne ($line = [Console]::In.ReadLine())) {
  try {
    $file, $text = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($line.Trim())) -split "`t", 2
    $text = [Security.SecurityElement]::Escape($text)
    $speaker.SetOutputToWaveFile($file)
    $speaker.SpeakSsml("<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='en-US'><prosody pitch='+25%' rate='+20%'>$text</prosody></speak>")
    $speaker.SetOutputToNull()
    [Console]::Out.WriteLine('OK')
  } catch {
    $speaker.SetOutputToNull()
    [Console]::Out.WriteLine('FAIL')
  }
}
