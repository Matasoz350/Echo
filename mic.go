package main

import (
	"errors"
	"strconv"
	"strings"
)

type microphone struct {
	ID, Name string
	Default  bool
	index    uint32
}

func selectMicrophone(devices []microphone, id string) (microphone, error) {
	for _, d := range devices {
		if (id == "" && d.Default) || (id != "" && id == d.ID) {
			return d, nil
		}
	}
	if id == "" {
		return microphone{}, errors.New("No default microphone found. Choose an input in Echo Core.")
	}
	return microphone{}, errors.New("The selected microphone is disconnected. Reconnect it or choose another input in Echo Core.")
}

// Apply gain to Echo's own signed 16-bit samples, never the system mixer.
// Return the peak in percent so the test and recognizer use identical audio.
func amplify(samples []int16, gain int) int {
	peak := 0
	for i, s := range samples {
		x := max(-32768, min(32767, int(s)*gain/100))
		samples[i] = int16(x)
		peak = max(peak, x, -x)
	}
	return (peak*100 + 16384) / 32768
}

func labelMicrophones(devices []microphone) {
	counts := map[string]int{}
	for _, d := range devices {
		counts[strings.ToLower(d.Name)]++
	}
	for i, d := range devices {
		if counts[strings.ToLower(d.Name)] > 1 {
			devices[i].Name += " · Input " + strconv.Itoa(int(d.index)+1)
		}
	}
}
