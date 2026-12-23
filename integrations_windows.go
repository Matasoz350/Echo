package main

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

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
	cmd.Env = append(os.Environ(), "ECHO_ACTION="+s.ID, "ECHO_PLAYER="+s.Profile, "ECHO_TARGET="+s.Name)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func steamRoots() []string {
	var roots []string
	for _, location := range []struct {
		root       registry.Key
		key, value string
	}{
		{registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"},
		{registry.CURRENT_USER, `Software\Valve\Steam`, "SteamExe"},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath"},
	} {
		k, err := registry.OpenKey(location.root, location.key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue(location.value)
		k.Close()
		if err != nil || !filepath.IsAbs(path) {
			continue
		}
		if location.value == "SteamExe" {
			path = filepath.Dir(path)
		}
		roots = append(roots, path)
	}
	if base := os.Getenv("ProgramFiles(x86)"); base != "" {
		roots = append(roots, filepath.Join(base, "Steam"))
	}
	return roots
}

func steamGame(ctx context.Context, name, profile string) error {
	id, err := resolveGame(ctx, steamRoots(), name)
	if err != nil {
		return err
	}
	if profile != "" && !steamProfileActive(profile) {
		return errors.New("The requested Steam profile is no longer active. Game launch stopped.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := registeredOpen("steam://rungameid/" + id); err != nil {
		return errors.New("Windows could not open the Steam game link. Check that the Steam desktop client is installed.")
	}
	return nil
}
func integrated(ctx context.Context, d *desktopTools, s desktopStep) error {
	switch s.ID {
	case "account":
		return selectSteamProfile(ctx, s)
	case "game":
		return steamGame(ctx, s.Name, s.Profile)
	case "music":
		if s.Name == "open" {
			return openPackaged(ctx, d, "Apple Music")
		}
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

// Observe Steam's status after dispatch. Never repeat a launch merely because
// a slow game hasn't appeared yet.
func steamStatus(ctx context.Context, s desktopStep) string {
	id, err := resolveGame(ctx, steamRoots(), s.Name)
	if err != nil {
		return "launch requested, status unknown"
	}
	deadline := time.NewTimer(7 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam\Apps\`+id, registry.QUERY_VALUE)
		if err == nil {
			running, _, _ := k.GetIntegerValue("Running")
			updating, _, _ := k.GetIntegerValue("Updating")
			k.Close()
			if running == 1 {
				return "Steam reports running"
			}
			if updating == 1 {
				return "Steam reports an update in progress"
			}
		}
		select {
		case <-ctx.Done():
			return "check stopped"
		case <-deadline.C:
			return "launch requested, still unconfirmed. Check Steam for sign-in, installation or an error."
		case <-ticker.C:
		}
	}
}
