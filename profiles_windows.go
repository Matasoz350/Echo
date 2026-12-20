package main

import (
	"context"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func steamProfileActive(name string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam\ActiveProcess`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	active, _, err := k.GetIntegerValue("ActiveUser")
	if err != nil || active == 0 {
		return false
	}
	pid, _, err := k.GetIntegerValue("pid")
	if err != nil || pid == 0 {
		return false
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(proc)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &size) != nil {
		return false
	}
	path := windows.UTF16ToString(buf[:size])
	if !strings.EqualFold(filepath.Base(path), "steam.exe") {
		return false
	}
	f, err := os.Open(filepath.Join(filepath.Dir(path), "config", "loginusers.vdf"))
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	return err == nil && info.Size() < 4<<20 && matchesPersona(f, name, active)
}

func selectSteamProfile(ctx context.Context, s desktopStep) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	active := func() bool { return steamProfileActive(s.Name) }
	if !active() {
		// Steam may expose only avatars. Keep observing while the user
		// chooses one manually if the named accessibility action is unavailable.
		done := make(chan struct{})
		go func() { defer close(done); _ = control(ctx, s) }()
		defer func() { cancel(); <-done }()
	}
	if err := waitForProfile(ctx, 600*time.Millisecond, active); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("Could not verify a unique active Steam display name. Check the name in Steam and finish signing in. No game was requested.")
		}
		return err
	}
	return nil
}
