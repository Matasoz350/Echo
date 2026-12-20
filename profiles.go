package main

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Only compare display names and the numeric Steam account ID. Never return
// other profile fields, send them to the model, or change sign-in settings.
var steamIDLine = regexp.MustCompile(`^"([0-9]{17})"\s*\{?$`)
var personaLine = regexp.MustCompile(`(?i)^"PersonaName"\s+("(?:[^"\\]|\\.)*")$`)

func matchesPersona(src io.Reader, target string, active uint64) bool {
	if active == 0 || target == "" {
		return false
	}
	const base uint64 = 76561197960265728
	scan := bufio.NewScanner(io.LimitReader(src, 4<<20))
	var id, found uint64
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "}" {
			id = 0
			continue
		}
		if m := steamIDLine.FindStringSubmatch(line); m != nil {
			id, _ = strconv.ParseUint(m[1], 10, 64)
			continue
		}
		if id == 0 {
			continue
		}
		if m := personaLine.FindStringSubmatch(line); m != nil {
			name, err := strconv.Unquote(m[1])
			if err == nil && strings.EqualFold(strings.TrimSpace(name), target) {
				if found != 0 && found != id {
					return false
				}
				found = id
			}
		}
	}
	return scan.Err() == nil && found > base && found-base == active
}

// Require two consecutive observations to avoid transient state during switching.
func waitForProfile(ctx context.Context, interval time.Duration, active func() bool) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	previous := false
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ok := active()
		if previous && ok {
			return nil
		}
		previous = ok
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
