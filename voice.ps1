$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
[Console]::InputEncoding = [Text.UTF8Encoding]::new($false)
function Emit($kind, $value = '') {
    [Console]::WriteLine(($kind + ' ' + $value))
    [Console]::Out.Flush()
}
try {
    Add-Type -AssemblyName System.Speech
    $p = $env:ECHO_SPEECH | ConvertFrom-Json
    if ($p.Mode -in @('voices','speak','test','stream','streamtest')) {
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
            if ($p.Mode -in @('test','streamtest')) { $speaker.SetOutputToNull() }
            else { $speaker.SetOutputToDefaultAudioDevice() }
            Emit 'speaking'
            if ($p.Text) { $speaker.Speak($p.Text) }
            if ($p.Mode -in @('stream','streamtest')) {
                while ($null -ne ($line = [Console]::In.ReadLine())) {
                    $segment = $line | ConvertFrom-Json
                    if ($segment) { $speaker.Speak([string]$segment) }
                    if ($p.Mode -eq 'streamtest') { Emit 'read' $segment }
                }
            }
        }
    } else {
        if ($p.Mode -ne 'clip') {
        # System.Speech queries Length and Position even for live streams.
        # Read complete blocks so partial pipe reads never signal end of input.
        Add-Type -TypeDefinition @'
using System;
using System.IO;
public sealed class EchoPcm : Stream {
    private readonly Stream input = Console.OpenStandardInput();
    private long position;
    public override bool CanRead { get { return true; } }
    public override bool CanWrite { get { return false; } }
    public override bool CanSeek { get { return false; } }
    public override long Length { get { return long.MaxValue; } }
    public override long Position { get { return position; } set { throw new NotSupportedException(); } }
    public override long Seek(long n, SeekOrigin origin) {
        if (origin == SeekOrigin.Current && n == 0) return position;
        throw new NotSupportedException();
    }
    public override int Read(byte[] data, int offset, int count) {
        int done = 0;
        while (done < count) {
            int read = input.Read(data,offset+done,count-done);
            if (read == 0) break;
            done += read;
        }
        position += done;
        return done;
    }
    public override void Flush() {}
    public override void SetLength(long value) { throw new NotSupportedException(); }
    public override void Write(byte[] data, int offset, int count) { throw new NotSupportedException(); }
}
'@
        }
        $format = [System.Speech.AudioFormat.SpeechAudioFormatInfo]::new(16000, [System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen, [System.Speech.AudioFormat.AudioChannel]::Mono)
        if ($p.Mode -eq 'pcmtest') {
            Emit 'capture'
            $source = [EchoPcm]::new()
            $buf = [byte[]]::new(2048)
            while ($source.Read($buf,0,$buf.Length) -gt 0) {}
            Emit 'tested' $source.Position
            return
        }
        $available = [System.Speech.Recognition.SpeechRecognitionEngine]::InstalledRecognizers()
        $choice = $available | Where-Object { if ($p.Language) { $_.Culture.Name -eq $p.Language } else { $_.Culture.Name -like 'en-*' } } | Select-Object -First 1
        if (!$choice -and !$p.Language) { $choice = $available | Select-Object -First 1 }
        if (!$choice -and $p.Mode -eq 'recognizetest') { Emit 'skip'; return }
        if (!$choice) { throw 'Install Windows speech recognition for the selected language in Language settings.' }
        $mic = [System.Speech.Recognition.SpeechRecognitionEngine]::new($choice)
        $mic.EndSilenceTimeout = [TimeSpan]::FromMilliseconds(320)
        $mic.EndSilenceTimeoutAmbiguous = [TimeSpan]::FromMilliseconds(650)
        if ($p.Mode -eq 'clip') {
            $audio = [IO.MemoryStream]::new()
            [Console]::OpenStandardInput().CopyTo($audio)
            $audio.Position = 0
            $mic.SetInputToAudioStream($audio,$format)
        } else {
            Emit 'capture'
            $mic.SetInputToAudioStream([EchoPcm]::new(),$format)
        }
        if ($p.Mode -eq 'recognizetest') {
            $mic.LoadGrammar([System.Speech.Recognition.DictationGrammar]::new())
            [void]$mic.Recognize([TimeSpan]::FromMilliseconds(300))
            Emit 'recognizer'
            return
        }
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
            Emit 'woke'
            return
        }
        $mic.LoadGrammar([System.Speech.Recognition.DictationGrammar]::new())
        $words = $mic.Recognize([TimeSpan]::FromSeconds(9))
        if ($words -and $words.Confidence -ge 0.68) { Emit 'heard' $words.Text }
        elseif ($words -and $words.Text) { Emit 'uncertain' $words.Text }
        else { Emit 'missed' }
    }
} catch {
    Emit 'error' ($_.Exception.Message -replace '[\r\n]+',' ')
} finally {
    if ($speaker) { $speaker.Dispose() }
    if ($mic) { $mic.Dispose() }
    if ($audio) { $audio.Dispose() }
}
