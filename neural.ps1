# The speech process is isolated so stopping it interrupts both generation
# and playback. The model and runtime paths are relative to its working folder.
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
[Console]::InputEncoding = [Text.UTF8Encoding]::new($false)
try {
    Add-Type -TypeDefinition @'
using System;
using System.IO;
using System.Media;
using System.Text;
using System.Threading;
using System.Diagnostics;
using System.Runtime.InteropServices;

public sealed class EchoSpeech : IDisposable {
    // sherpa-onnx v1.13.2, x64, c-api.h (SherpaOnnxOfflineTtsConfig).
    [StructLayout(LayoutKind.Explicit, Size=448)]
    struct Config {
        [FieldOffset(56)] public int threads;
        [FieldOffset(128)] public IntPtr model;
        [FieldOffset(136)] public IntPtr voices;
        [FieldOffset(144)] public IntPtr tokens;
        [FieldOffset(152)] public IntPtr dataDir;
        [FieldOffset(160)] public float length;
        [FieldOffset(424)] public int sentences;
        [FieldOffset(440)] public float silence;
    }
    const string Lib = "sherpa-onnx-c-api.dll";
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode)] static extern bool SetDllDirectory(string dir);
    [DllImport(Lib)] static extern IntPtr SherpaOnnxCreateOfflineTts(ref Config c);
    [DllImport(Lib)] static extern void SherpaOnnxDestroyOfflineTts(IntPtr tts);
    [DllImport(Lib)] static extern IntPtr SherpaOnnxOfflineTtsGenerate(IntPtr tts, byte[] text, int voice, float speed);
    [DllImport(Lib)] static extern void SherpaOnnxDestroyOfflineTtsGeneratedAudio(IntPtr audio);
    IntPtr engine;
    public EchoSpeech() {
        if (!SetDllDirectory(Directory.GetCurrentDirectory())) throw new Exception("Voice runtime unavailable");
        Config c = new Config { threads=4, length=1.0f, sentences=1, silence=0.55f,
            model=Marshal.StringToHGlobalAnsi("model.int8.onnx"), voices=Marshal.StringToHGlobalAnsi("voices.bin"),
            tokens=Marshal.StringToHGlobalAnsi("tokens.txt"), dataDir=Marshal.StringToHGlobalAnsi("espeak-ng-data") };
        try { engine=SherpaOnnxCreateOfflineTts(ref c); }
        finally {
            Marshal.FreeHGlobal(c.model); Marshal.FreeHGlobal(c.voices);
            Marshal.FreeHGlobal(c.tokens); Marshal.FreeHGlobal(c.dataDir);
        }
        if (engine==IntPtr.Zero) throw new Exception("Voice could not load");
    }
    public void Say(string text, int speaker, float speed, bool test) {
        if (String.IsNullOrWhiteSpace(text)) return;
        IntPtr audio=SherpaOnnxOfflineTtsGenerate(engine, Encoding.UTF8.GetBytes(text+"\0"), speaker, speed);
        if (audio==IntPtr.Zero) throw new Exception("No audio returned");
        int rate,n;
        float[] samples;
        try {
            n=Marshal.ReadInt32(audio,8);
            rate=Marshal.ReadInt32(audio,12);
            if(n<1 || n>16000000 || rate<8000 || rate>96000) throw new Exception("Invalid audio");
            samples=new float[n];
            Marshal.Copy(Marshal.ReadIntPtr(audio),samples,0,n);
        } finally { SherpaOnnxDestroyOfflineTtsGeneratedAudio(audio); }
        using(var audioStream=new MemoryStream()) {
            var w=new BinaryWriter(audioStream);
            w.Write(Encoding.ASCII.GetBytes("RIFF"));w.Write(36+n*2);
            w.Write(Encoding.ASCII.GetBytes("WAVEfmt "));w.Write(16);w.Write(65537);
            w.Write(rate);w.Write(rate*2);w.Write(1048578);
            w.Write(Encoding.ASCII.GetBytes("data"));w.Write(n*2);
            double energy=0;
            foreach(float v in samples) {
                w.Write((short)Math.Min(32767,Math.Max(-32768,v*32767)));
                energy+=v*v;
            }
            w.Flush();
            if(test){Console.WriteLine("samples "+(energy>0.01?n:0));return;}
            audioStream.Position=0;
            using(var player=new SoundPlayer(audioStream)) {
                player.Load();
                Console.WriteLine("speaking ");
                player.Play();
                var clock=Stopwatch.StartNew();
                while(true) {
                    int i=(int)(clock.ElapsedMilliseconds*rate/1000);
                    if(i>=n)break;
                    double peak=0;
                    for(int j=i;j<Math.Min(i+rate/20,n);j+=4)peak=Math.Max(peak,Math.Abs(samples[j]));
                    Console.WriteLine("amplitude "+Math.Min(100,(int)(peak*175)));
                    Thread.Sleep(45);
                }
                Thread.Sleep(50);
                Console.WriteLine("amplitude 0");
            }
        }
    }
    public void Dispose() {if(engine!=IntPtr.Zero)SherpaOnnxDestroyOfflineTts(engine);engine=IntPtr.Zero;}
}
'@
    $p = $env:ECHO_SPEECH | ConvertFrom-Json
    $engine = [EchoSpeech]::new()
    $speaker = [int]($p.Voice.Substring(7))
    $speed = 1.0 + 0.075 * $p.Rate
    $engine.Say($p.Text,$speaker,$speed,($p.Mode -eq 'test'))
    if ($p.Mode -eq 'stream') {
        while ($null -ne ($line = [Console]::In.ReadLine())) {
            $segment = $line | ConvertFrom-Json
            $engine.Say([string]$segment,$speaker,$speed,$false)
        }
    }
} catch {
    [Console]::WriteLine("error "+($_.Exception.Message -replace '[\r\n]+',' '))
} finally {
    if ($engine) { $engine.Dispose() }
}
