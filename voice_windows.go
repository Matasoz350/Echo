package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

//go:embed voice.ps1
var voiceScript string

//go:embed neural.ps1
var neuralScript string

var neuralID = regexp.MustCompile(`^kokoro:(?:[0-9]|10)$`)

func speakerFolder() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "Voice", "Speakers")
}
func hasSpeakers() bool {
	dir := speakerFolder()
	if dir == "" {
		return false
	}
	for _, file := range []string{"sherpa-onnx-c-api.dll", "onnxruntime.dll", "model.int8.onnx", "tokens.txt", "voices.bin", "espeak-ng-data/phontab"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			return false
		}
	}
	return true
}

type voiceRequest struct {
	speakerDir                      string
	Mode, Voice, Language, Text, ID string
	Microphone                      string
	Gain                            int
	WindowsOnly                     bool
	audio                           []byte
	chunks                          chan string
	Rate, Parent                    int
}

type speechWorker struct {
	mu     sync.Mutex
	wg     sync.WaitGroup
	cancel context.CancelFunc
	send   func(event)
	closed bool
	stream voiceRequest
}

func (v *speechWorker) start(p voiceRequest) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed {
		return errors.New("Echo is closing.")
	}
	if p.Mode == "part" || p.Mode == "finish" {
		if v.stream.chunks == nil || v.stream.ID != p.ID {
			return nil
		}
		if p.Mode == "finish" {
			close(v.stream.chunks)
			v.stream = voiceRequest{}
			return nil
		}
		if len(p.Text) > 12000 {
			return errors.New("Speech segment too long.")
		}
		select {
		case v.stream.chunks <- p.Text:
			return nil
		default:
			return errors.New("Speech queue full.")
		}
	}
	if v.cancel != nil {
		v.cancel()
	}
	v.stream = voiceRequest{}
	switch p.Mode {
	case "stop":
		return nil
	case "stream":
		p.chunks = make(chan string, 96)
		v.stream = p
	case "wake", "listen", "speak", "voices", "meter":
	default:
		return errors.New("Unknown voice mode.")
	}
	if p.Gain == 0 {
		p.Gain = 100
	}
	if p.Gain < 50 || p.Gain > 400 || len(p.Microphone) > 1024 || len(p.Text) > 12000 || len(p.Voice) > 256 || len(p.Language) > 32 || p.Rate < -5 || p.Rate > 5 {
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
		if p.Mode == "listen" || p.Mode == "wake" {
			if err := dictate(ctx, p, emit); err != nil {
				emit("error", err.Error())
			}
		} else if p.Mode == "meter" {
			test, done := context.WithTimeout(ctx, 20*time.Second)
			defer done()
			if err := recordPCM(test, p, nil, emit); err != nil {
				emit("error", err.Error())
			}
		} else if neuralID.MatchString(p.Voice) && (p.Mode == "stream" || p.Mode == "speak") {
			started := false
			failed := false
			err := runSpeech(ctx, p, func(k, s string) {
				if k == "error" {
					failed = true
					return
				}
				if k == "speaking" {
					started = true
				}
				emit(k, s)
			})
			if ctx.Err() == nil && (err != nil || failed) {
				if started {
					emit("error", "Voice playback stopped. Try another voice.")
				} else {
					emit("voiceFallback", "Neural voice unavailable. Using the Windows voice.")
					p.Voice = ""
					if err := runSpeech(ctx, p, emit); err != nil {
						emit("error", err.Error())
					}
				}
			}
		} else if err := runSpeech(ctx, p, emit); err != nil {
			emit("error", err.Error())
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
		if p.Mode == "speak" || p.Mode == "stream" {
			timeout = 6 * time.Minute
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	// Speech text and PCM never become PowerShell commands.
	p.Parent = os.Getpid()
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	worker, kill := context.WithCancel(ctx)
	defer kill()
	script := voiceScript
	neural := neuralID.MatchString(p.Voice) && (p.Mode == "speak" || p.Mode == "stream" || p.Mode == "test")
	if neural {
		script = neuralScript
	}
	cmd := exec.CommandContext(worker, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	if neural {
		cmd.Dir = speakerFolder()
		if p.speakerDir != "" {
			cmd.Dir = p.speakerDir
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "ECHO_SPEECH="+string(data))
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer input.Close()
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var feed sync.WaitGroup
	var audioErr error
	if p.Mode == "clip" {
		feed.Add(1)
		go func() { defer feed.Done(); defer input.Close(); _, _ = input.Write(p.audio) }()
	}
	if p.chunks != nil {
		feed.Add(1)
		go func() {
			defer feed.Done()
			defer input.Close()
			for {
				select {
				case <-ctx.Done():
					return
				case chunk, ok := <-p.chunks:
					if !ok {
						return
					}
					b, _ := json.Marshal([]string{chunk})
					if _, err := fmt.Fprintln(input, string(b)); err != nil {
						return
					}
				}
			}
		}()
	}
	scan := bufio.NewScanner(pipe)
	capturing := false
	for scan.Scan() {
		k, s, _ := strings.Cut(strings.TrimPrefix(scan.Text(), "\ufeff"), " ")
		if k == "capture" && (p.Mode == "pcmtest" || p.Mode == "recognizetest") {
			feed.Add(1)
			go func() { defer feed.Done(); defer input.Close(); _, _ = input.Write(make([]byte, 32000)) }()
			continue
		}
		if k == "capture" && !capturing && p.Mode == "wake" {
			capturing = true
			feed.Add(1)
			go func() {
				defer feed.Done()
				defer input.Close()
				audioErr = recordPCM(ctx, p, input, emit)
				if audioErr != nil && !isPipeClosed(audioErr) {
					kill()
				}
			}()
			continue
		}
		emit(k, s)
	}
	stop()
	err = cmd.Wait()
	feed.Wait()
	if audioErr != nil && !isPipeClosed(audioErr) {
		return audioErr
	}
	if err != nil {
		return errors.New("Windows speech unavailable. Check your speech pack and microphone settings.")
	}
	return scan.Err()
}

func isPipeClosed(audioErr error) bool {
	return errors.Is(audioErr, io.ErrClosedPipe) || errors.Is(audioErr, os.ErrClosed) || errors.Is(audioErr, windows.ERROR_BROKEN_PIPE) || errors.Is(audioErr, windows.ERROR_NO_DATA)
}
