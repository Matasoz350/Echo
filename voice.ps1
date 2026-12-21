$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
[Console]::InputEncoding = [Text.UTF8Encoding]::new($false)
function Emit($kind, $value = '') {
    [Console]::WriteLine(($kind + ' ' + $value))
    [Console]::Out.Flush()
}
try {
    Add-Type -AssemblyName System.Speech
    $p = [Console]::In.ReadToEnd() | ConvertFrom-Json
    if ($p.Mode -in @('voices','speak','test')) {
        $speaker = [System.Speech.Synthesis.SpeechSynthesizer]::new()
        if ($p.Mode -eq 'voices') {
            foreach ($v in $speaker.GetInstalledVoices()) {
                if ($v.Enabled) { Emit 'voice' $v.VoiceInfo.Name }
            }
            foreach ($r in [System.Speech.Recognition.SpeechRecognitionEngine]::InstalledRecognizers()) {
                Emit 'language' $r.Culture.Name
            }
        } else {
            if ($p.Voice) { $speaker.SelectVoice($p.Voice) }
            $speaker.Rate = $p.Rate
            if ($p.Mode -eq 'test') { $speaker.SetOutputToNull() }
            else { $speaker.SetOutputToDefaultAudioDevice() }
            Emit 'speaking'
            $speaker.Speak($p.Text)
        }
    } else {
        $available = [System.Speech.Recognition.SpeechRecognitionEngine]::InstalledRecognizers()
        $choice = $available | Where-Object { if ($p.Language) { $_.Culture.Name -eq $p.Language } else { $_.Culture.Name -like 'en-*' } } | Select-Object -First 1
        if (!$choice -and !$p.Language) { $choice = $available | Select-Object -First 1 }
        if (!$choice) { throw 'Install Windows speech recognition for the selected language in Language settings.' }
        $mic = [System.Speech.Recognition.SpeechRecognitionEngine]::new($choice)
        $mic.SetInputToDefaultAudioDevice()
        if ($p.Mode -eq 'wake') {
            $phrase = [System.Speech.Recognition.GrammarBuilder]::new()
            $phrase.Culture = $choice.Culture
            $phrase.Append('Hey Echo')
            $mic.LoadGrammar([System.Speech.Recognition.Grammar]::new($phrase))
            Emit 'armed'
            do {
                $hit = $mic.Recognize([TimeSpan]::FromSeconds(5))
                if (!(Get-Process -Id $p.Parent -ErrorAction SilentlyContinue)) { exit }
            } until ($hit -and $hit.Confidence -ge 0.80)
            $mic.UnloadAllGrammars()
        }
        $mic.LoadGrammar([System.Speech.Recognition.DictationGrammar]::new())
        Emit 'listening'
        $words = $mic.Recognize([TimeSpan]::FromSeconds(9))
        if ($words -and $words.Confidence -ge 0.45) { Emit 'heard' $words.Text }
        else { Emit 'missed' }
    }
} catch {
    Emit 'error' ($_.Exception.Message -replace '[\r\n]+',' ')
} finally {
    if ($speaker) { $speaker.Dispose() }
    if ($mic) { $mic.Dispose() }
}
