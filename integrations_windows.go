package main

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed controls.ps1
var controls string

// Only fixed code runs. User names travel as data in the child environment.
func control(ctx context.Context, s desktopStep) error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", controls)
	cmd.Env = append(os.Environ(), "ECHO_ACTION="+s.ID, "ECHO_TARGET="+s.Name)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

var libraryPath = regexp.MustCompile("(?i)\"path\"\\s+\"([^\"]+)\"")
var gameTitle = regexp.MustCompile("(?i)\"name\"\\s+\"([^\"]+)\"")
var gameFile = regexp.MustCompile("^appmanifest_([0-9]+)\\.acf$")

func steamGame(ctx context.Context, name string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Software\\Valve\\Steam", registry.QUERY_VALUE)
	if err != nil {
		return errors.New("Steam library unavailable. Sign in to Steam first.")
	}
	defer k.Close()
	root, _, err := k.GetStringValue("SteamPath")
	if err != nil || !filepath.IsAbs(root) {
		return errors.New("Cannot locate Steam.")
	}
	libraries := []string{root}
	data, _ := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
	for _, m := range libraryPath.FindAllStringSubmatch(string(data), -1) {
		path := strings.ReplaceAll(m[1], "\\\\", "\\")
		if filepath.IsAbs(path) && !strings.HasPrefix(path, "\\\\") {
			libraries = append(libraries, path)
		}
	}
	id := ""
	for _, library := range libraries {
		dir := filepath.Join(library, "steamapps")
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			match := gameFile.FindStringSubmatch(entry.Name())
			if match == nil {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			title := gameTitle.FindStringSubmatch(string(raw))
			if title != nil && sameGame(title[1], name) {
				if id != "" && id != match[1] {
					return errors.New("Two installed titles match. Use the full Steam title.")
				}
				id = match[1]
			}
		}
	}
	if id == "" {
		return errors.New("No installed Steam game matched. Use the exact title in Library.")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return registeredOpen("steam://rungameid/" + id)
}
func integrated(ctx context.Context, d *desktopTools, s desktopStep) error {
	switch s.ID {
	case "account":
		err := control(ctx, s)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg := "Echo requested the visible Steam profile " + s.Name + "."
		if err != nil {
			msg = "Choose " + s.Name + " in Steam and complete any sign-in there."
		}
		return confirmAction(ctx, d, msg+"\n\nClick OK only when Steam shows "+s.Name+" as the active account. Cancel stops the remaining steps.")
	case "game":
		return steamGame(ctx, s.Name)
	case "music":
		if err := control(ctx, s); err != nil {
			if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 3 {
				return errors.New("Apple Music for Windows was not found.")
			}
			return errors.New("No controllable Apple Music session. Open Apple Music, start a track once and retry.")
		}
		return nil
	}
	return errors.New("That step is unsupported. Remaining steps were stopped.")
}
