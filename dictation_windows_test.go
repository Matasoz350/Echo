package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Generate a greeting in memory and exercise the real Windows CLI via stdin.
// No audio device, network service or private recordings are used.
func TestPackagedEnglishGreeting(t *testing.T) {
	dir, err := filepath.Abs("Voice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("Run tools/voicepack.py to test the portable pack")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	speak := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Speech
$voice=[System.Speech.Synthesis.SpeechSynthesizer]::new()
$stream=[IO.MemoryStream]::new()
$format=[System.Speech.AudioFormat.SpeechAudioFormatInfo]::new(16000,[System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen,[System.Speech.AudioFormat.AudioChannel]::Mono)
$voice.SetOutputToAudioStream($stream,$format)
$voice.Speak("Hello, hello.")
$voice.Dispose()
$data=$stream.ToArray()
[Console]::OpenStandardOutput().Write($data,0,$data.Length)`)
	speech, err := speak.Output()
	if err != nil || len(speech) < 3200 {
		t.Fatal("test voice", len(speech), err)
	}
	pcm := append(make([]byte, 8000), speech...)
	pcm = append(pcm, make([]byte, 32000)...)
	clip := feedClip(pcm)
	data, err := clip.audio()
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := transcribe(ctx, filepath.Join(dir, "whisper-cli.exe"), filepath.Join(dir, "base.en.bin"), data, hideSpeech)
	if err != nil || !strings.Contains(strings.ToLower(text), "hello") {
		t.Fatal("Whisper greeting", text, err)
	}
}
