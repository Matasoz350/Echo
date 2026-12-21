package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func voicePack() (string, string) {
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	folder := filepath.Join(filepath.Dir(exe), "Voice")
	return filepath.Join(folder, "whisper-cli.exe"), filepath.Join(folder, "base.en.bin")
}
func hasWhisper() bool {
	cli, model := voicePack()
	binary, err := os.Stat(cli)
	if err != nil || !binary.Mode().IsRegular() {
		return false
	}
	info, err := os.Stat(model)
	return err == nil && info.Size() == 59721011
}
func hideSpeech(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// The test button, mic button and post-wake dictation use the same path.
// Collect a bounded phrase before starting recognition. This avoids losing
// first words during recognizer startup and never writes an audio file.
func dictate(ctx context.Context, p voiceRequest, emit func(string, string)) error {
	if p.Mode == "wake" {
		woke := false
		err := runSpeech(ctx, p, func(k, s string) {
			if k == "woke" {
				woke = true
				return
			}
			emit(k, s)
		})
		if err != nil || !woke || ctx.Err() != nil {
			return err
		}
	}
	clip := new(utterance)
	device := "Microphone"
	err := recordPCM(ctx, p, clip, func(k, s string) {
		emit(k, s)
		if k == "input" {
			device = s
			emit("listening", "")
		}
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && !errors.Is(err, errClipReady) {
		return err
	}
	pcm, err := clip.audio()
	if err != nil {
		return fmt.Errorf("%s · %w", device, err)
	}
	useEnglish := p.Language == "" || strings.HasPrefix(strings.ToLower(p.Language), "en-")
	if !p.WindowsOnly && useEnglish && hasWhisper() {
		emit("decoding", "Whisper")
		cli, model := voicePack()
		words, clear, e := transcribe(ctx, cli, model, pcm, hideSpeech)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e == nil && words != "" {
			if clear && clip.clipped < len(pcm)/100 {
				emit("heard", words)
			} else {
				emit("uncertain", words)
			}
			return nil
		}
		// The same recording can be retried locally without asking the user
		// to speak twice. An empty decode is never replaced with canned text.
		if e != nil {
			emit("fallback", "Whisper couldn't start. Trying Windows speech.")
		} else {
			emit("fallback", "No words from Whisper. Trying Windows speech.")
		}
	}
	emit("decoding", "Windows")
	p.Mode = "clip"
	p.audio = pcm
	return runSpeech(ctx, p, emit)
}
