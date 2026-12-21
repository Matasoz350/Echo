package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Exercise the actual process, Unicode JSON pipe and speech synthesis without
// touching a microphone or sending sound to the runner's desktop.
func TestVoiceWorker(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	var voice string
	speaking := false
	emit := func(k, s string) {
		switch k {
		case "error":
			t.Error(s)
		case "voice":
			voice = s
		case "speaking":
			speaking = true
		}
	}
	if err := runSpeech(ctx, voiceRequest{Mode: "voices"}, emit); err != nil {
		t.Fatal(err)
	}
	if voice == "" {
		t.Skip("No Windows voice installed")
	}
	if err := runSpeech(ctx, voiceRequest{Mode: "test", Voice: voice, Text: "Hello, Echo. Žąsis. 'Quote' $variable"}, emit); err != nil || !speaking {
		t.Fatal("test speech failed", err)
	}
}

func TestSpeechSegments(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	chunks := make(chan string, 2)
	chunks <- "First sentence."
	chunks <- "Unicode Žąsis. 'Quote' $variable"
	close(chunks)
	var got []string
	err := runSpeech(ctx, voiceRequest{Mode: "streamtest", chunks: chunks}, func(k, s string) {
		if k == "error" {
			t.Error(s)
		}
		if k == "read" {
			got = append(got, s)
		}
	})
	if err != nil || len(got) != 2 || got[1] != "Unicode Žąsis. 'Quote' $variable" {
		t.Fatal(err, got)
	}
}

func TestAudioPipe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	passed := false
	err := runSpeech(ctx, voiceRequest{Mode: "pcmtest"}, func(k, s string) {
		if k == "error" {
			t.Error(s)
		}
		if k == "tested" && s == "32000" {
			passed = true
		}
	})
	if err != nil || !passed {
		t.Fatal(err, passed)
	}
}

func TestInputEnumeration(t *testing.T) {
	for _, d := range microphones() {
		if d.Name == "" || d.ID == "" {
			t.Fatal("missing input metadata")
		}
	}
}

func TestRecognitionStream(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var status string
	err := runSpeech(ctx, voiceRequest{Mode: "recognizetest"}, func(k, s string) {
		if k == "error" {
			t.Error(s)
		}
		if k == "skip" || k == "recognizer" {
			status = k
		}
	})
	if status == "skip" {
		t.Skip("No desktop speech recognizer installed")
	}
	if err != nil || status != "recognizer" {
		t.Fatal(err, status)
	}
}

func TestNeuralSpeech(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("Voice", "Speakers"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("Run tools/voicepack.py first")
	}
	for _, id := range []string{"kokoro:1", "kokoro:10"} {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		samples := 0
		err := runSpeech(ctx, voiceRequest{Mode: "test", Voice: id, Text: "Hello from Echo. This is a voice test.", speakerDir: dir}, func(k, s string) {
			if k == "error" {
				t.Error(s)
			}
			if k == "samples" {
				samples, _ = strconv.Atoi(s)
			}
		})
		cancel()
		if err != nil || samples < 5000 {
			t.Fatal(id, samples, err)
		}
	}
}
