package main

import (
	"context"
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
