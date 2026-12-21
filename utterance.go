package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const sampleRate = 16000
const frameSamples = sampleRate / 50 // 20 ms, signed 16-bit mono.
var errClipReady = errors.New("end of phrase")

// Keep the start of short words, including speech that starts immediately
// after the mic opens. A brief click or continuous quiet hum is not a request.
type utterance struct {
	pcm                         []byte
	frames, active, first, last int
	peak, clipped               int
	floor                       [40]float64
}

func (u *utterance) Write(b []byte) (int, error) {
	u.pcm = append(u.pcm, b...)
	for (u.frames+1)*frameSamples*2 <= len(u.pcm) {
		off := u.frames * frameSamples * 2
		var energy float64
		for i := off; i < off+2*frameSamples; i += 2 {
			x := int(int16(binary.LittleEndian.Uint16(u.pcm[i:])))
			u.peak = max(u.peak, x, -x)
			if x >= 32760 || x <= -32760 {
				u.clipped++
			}
			energy += float64(x * x)
		}
		rms := math.Sqrt(energy / frameSamples)
		u.floor[u.frames%len(u.floor)] = rms
		u.frames++
		// Only measured frames count toward the ambient floor. Revisit the
		// leading frames so a word spoken before the first pause is retained.
		n := min(u.frames, len(u.floor))
		noise := u.floor[0]
		for _, v := range u.floor[:n] {
			noise = min(noise, v)
		}
		threshold := max(65, noise*2.35)
		if u.active == 0 {
			hits, first, last := 0, 0, 0
			for i := u.frames - n; i < u.frames; i++ {
				if u.floor[i%len(u.floor)] <= threshold {
					continue
				}
				if hits == 0 {
					first = i + 1
				}
				hits++
				last = i + 1
			}
			if hits >= 4 {
				u.first, u.last, u.active = first, last, hits
			}
		} else if rms > min(1300, threshold) {
			u.active++
			u.last = u.frames
		}
		if u.active >= 4 && u.frames-u.last >= 42 || u.frames >= 1100 || (u.active < 4 && u.frames >= 450) {
			return len(b), errClipReady
		}
	}
	return len(b), nil
}

func (u *utterance) audio() ([]byte, error) {
	if u.peak < 32 {
		return nil, errors.New("No microphone signal. Check mute and use Test mic in Echo Core.")
	}
	if u.active < 4 {
		return nil, errors.New("Too little speech detected. Check your input and boost in Echo Core, then try again.")
	}
	// Leave some quiet audio on either side. Normalize a copy, with bounded
	// gain so a nearly silent recording is never boosted to full volume.
	from := max(0, u.first-17) * frameSamples * 2
	to := min(u.frames, u.last+30) * frameSamples * 2
	data := append([]byte(nil), u.pcm[from:to]...)
	gain := min(10.0, 21500.0/float64(u.peak))
	for i := 0; i < len(data); i += 2 {
		x := int16(binary.LittleEndian.Uint16(data[i:]))
		binary.LittleEndian.PutUint16(data[i:], uint16(int16(float64(x)*gain)))
	}
	return data, nil
}

func waveFile(pcm []byte) []byte {
	var out bytes.Buffer
	out.WriteString("RIFF")
	number := func(n int) { _ = binary.Write(&out, binary.LittleEndian, uint32(n)) }
	number(len(pcm) + 36)
	out.WriteString("WAVEfmt ")
	number(16)
	number(0x00010001) // PCM, mono
	number(sampleRate)
	number(sampleRate * 2)
	number(0x00100002) // two bytes per frame, 16 bits per sample
	out.WriteString("data")
	number(len(pcm))
	out.Write(pcm)
	return out.Bytes()
}

func speechText(data []byte) (string, bool, error) {
	var response struct {
		Transcription []struct {
			Text   string
			Tokens []struct {
				Text string
				P    float64
			}
		}
	}
	if err := json.Unmarshal(data, &response); err != nil || response.Transcription == nil {
		return "", false, errors.New("The offline speech engine returned an unreadable result.")
	}
	var text []string
	var score, count float64
	for _, seg := range response.Transcription {
		text = append(text, seg.Text)
		for _, token := range seg.Tokens {
			if strings.HasPrefix(token.Text, "<|") || strings.IndexFunc(token.Text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
				continue
			}
			score += token.P
			count++
		}
	}
	words := strings.Join(strings.Fields(strings.Join(text, " ")), " ")
	if words == "" || strings.HasPrefix(words, "[") || strings.HasPrefix(words, "(") || len(words) > 4000 {
		return "", false, nil
	}
	// Low-confidence words remain editable and cannot trigger auto-send.
	return words, count > 0 && score/count >= 0.52, nil
}

func transcribe(ctx context.Context, cli, model string, pcm []byte, configure func(*exec.Cmd)) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	// whisper.cpp 1.9.2 opens CON instead of the redirected stdout pipe
	// for "-of -" on Windows. Use a unique, short-lived JSON result. Audio
	// is piped directly from memory. No chat content is passed as an argument.
	temp, err := os.MkdirTemp("", "echo-speech-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(temp)
	result := filepath.Join(temp, "result")
	if filepath.Dir(cli) == filepath.Dir(model) {
		model = filepath.Base(model)
	}
	cmd := exec.CommandContext(ctx, cli, "-m", model, "-l", "en", "-ng", "-t", "4", "-np", "-nt", "-ojf", "-of", result, "-f", "-")
	cmd.Dir = filepath.Dir(cli)
	if configure != nil {
		configure(cmd)
	}
	cmd.Stdin = bytes.NewReader(waveFile(pcm))
	out, err := cmd.Output()
	if err != nil {
		return "", false, err
	}
	data, err := os.ReadFile(result + ".json")
	if err == nil {
		return speechText(data)
	}
	// If Windows could not encode a temporary directory path, the regular
	// text stream is still available. Always review it without token scores.
	words := strings.Join(strings.Fields(string(out)), " ")
	if words != "" && len(words) <= 4000 {
		return words, false, nil
	}
	return "", false, err
}
