package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

//go:embed voice.ps1
var voiceScript string

type voiceRequest struct {
	Mode, Voice, Language, Text, ID string
	Rate, Parent                    int
}

type speechWorker struct {
	mu     sync.Mutex
	wg     sync.WaitGroup
	cancel context.CancelFunc
	send   func(event)
	closed bool
}

func (v *speechWorker) start(p voiceRequest) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return errors.New("Echo is closing.")
	}
	if v.cancel != nil {
		v.cancel()
	}
	switch p.Mode {
	case "stop":
		return nil
	case "wake", "listen", "speak", "voices":
	default:
		return errors.New("Unknown voice mode.")
	}
	if len(p.Text) > 12000 || len(p.Voice) > 256 || len(p.Language) > 32 || p.Rate < -5 || p.Rate > 5 {
		return errors.New("Invalid speech options.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel = cancel
	v.wg.Add(1)
	go func() {
		defer v.wg.Done()
		defer cancel()
		emit := func(k, s string) {
			if ctx.Err() == nil {
				v.send(event{Job: "voice", ChatID: p.ID, Kind: k, Text: s})
			}
		}
		if err := runSpeech(ctx, p, emit); err != nil {
			emit("error", "Windows speech unavailable. Check your speech pack and microphone settings.")
		}
		emit("end", "")
	}()
	return nil
}

func (v *speechWorker) close() {
	v.mu.Lock()
	v.closed = true
	if v.cancel != nil {
		v.cancel()
	}
	v.mu.Unlock()
	v.wg.Wait()
}

func runSpeech(ctx context.Context, p voiceRequest, emit func(string, string)) error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	if p.Mode != "wake" {
		timeout := 45 * time.Second
		if p.Mode == "speak" {
			timeout = 6 * time.Minute
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	// Keep arbitrary speech text out of PowerShell syntax and process arguments.
	p.Parent = os.Getpid()
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", voiceScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewReader(data)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	scan := bufio.NewScanner(pipe)
	for scan.Scan() {
		k, s, _ := strings.Cut(strings.TrimPrefix(scan.Text(), "\ufeff"), " ")
		emit(k, s)
	}
	return cmd.Wait()
}
