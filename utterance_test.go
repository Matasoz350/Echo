package main

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func feedClip(pcm []byte) *utterance {
	u := new(utterance)
	for len(pcm) > 0 {
		n := min(len(pcm), 1280)
		if _, err := u.Write(pcm[:n]); errors.Is(err, errClipReady) {
			break
		}
		pcm = pcm[n:]
	}
	return u
}
func TestShortPhrase(t *testing.T) {
	for _, level := range []int16{0, 2, 100, 10000} {
		pcm := make([]byte, sampleRate*2*10)
		for i := 0; i < sampleRate/3; i++ {
			binary.LittleEndian.PutUint16(pcm[2*i:], uint16(level))
		}
		u := feedClip(pcm)
		data, err := u.audio()
		if level < 65 {
			if err == nil || u.frames != 450 {
				t.Fatal("accepted silence", u.frames)
			}
			continue
		}
		if err != nil || u.frames >= 75 || len(data) == 0 || binary.LittleEndian.Uint16(data) < uint16(level) {
			t.Fatal(err, u.frames)
		}
		wav := waveFile(data)
		if string(wav[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(wav[40:])) != len(data) || len(wav) != 44+len(data) {
			t.Fatal("bad WAV")
		}
	}
}
func TestTranscriptReview(t *testing.T) {
	for _, row := range []struct {
		json, want string
		auto       bool
	}{
		{`{"transcription":[{"text":" Hello.","tokens":[{"text":" Hello","p":0.8}]}]}`, "Hello.", true},
		{`{"transcription":[{"text":" Hello?","tokens":[{"text":" Hello","p":0.2},{"text":"<|endoftext|>","p":1}]}]}`, "Hello?", false},
		{`{"transcription":[{"text":"[silence]"}]}`, "", false},
	} {
		got, auto, err := speechText([]byte(row.json))
		if err != nil || got != row.want || auto != row.auto {
			t.Error(got, auto, err)
		}
	}
}

// Optional end-to-end corpus of generated mono PCM sample clips.
func TestLocalVoiceCorpus(t *testing.T) {
	dir := os.Getenv("ECHO_TEST_CORPUS")
	if dir == "" {
		t.Skip("no local voice corpus")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.pcm"))
	if len(files) == 0 {
		t.Fatal("empty corpus")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		u := feedClip(data)
		pcm, err := u.audio()
		if err != nil {
			t.Fatal(f, err)
		}
		words, clear, err := transcribe(context.Background(), os.Getenv("ECHO_TEST_CLI"), filepath.Join(dir, "base.bin"), pcm, nil)
		t.Log(filepath.Base(f), words, clear, err)
		if err != nil || words == "" || strings.Contains(f, "hello") && !strings.Contains(strings.ToLower(words), "hello") {
			t.Fail()
		}
	}
}

func TestBackgroundBeforeSpeech(t *testing.T) {
	// A steady input above the quiet-speech floor must not end the recording
	// while the user is still waiting to speak.
	pcm := make([]byte, sampleRate*2*10)
	for i := 0; i < len(pcm); i += 2 {
		binary.LittleEndian.PutUint16(pcm[i:], uint16(160+i%9))
	}
	if _, err := feedClip(pcm).audio(); err == nil {
		t.Fatal("background triggered recognition")
	}
	for i := sampleRate * 6; i < sampleRate*7; i += 2 {
		binary.LittleEndian.PutUint16(pcm[i:], uint16(1200))
	}
	u := feedClip(pcm)
	if _, err := u.audio(); err != nil || u.first < 150 || u.last != 175 {
		t.Fatal("missed delayed phrase", u.first, u.last, err)
	}
}
