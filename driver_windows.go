package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed observe.ps1
var observeScript string

func observeApp(ctx context.Context, w windowRef, g goal) (appView, error) {
	var view appView
	if _, _, e := clientSize(w); e != nil {
		return view, e
	}
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return view, e
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", observeScript)
	dest, _ := url.Parse(g.URL)
	cmd.Env = append(windowEnv(w), "ECHO_HOST="+strings.TrimPrefix(dest.Hostname(), "www."), "ECHO_CONTACT="+g.Contact, "ECHO_VIDEO="+g.Media)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	data, e := cmd.Output()
	if e != nil || json.Unmarshal(data, &view) != nil {
		return view, errors.New("Windows couldn't read the visible controls. Use Screen and select the app window.")
	}
	return view, nil
}

func browserPath(app string) string {
	spec, ok := map[string][2]string{"brave": {"brave.exe", `BraveSoftware\Brave-Browser\Application`}, "edge": {"msedge.exe", `Microsoft\Edge\Application`}, "chrome": {"chrome.exe", `Google\Chrome\Application`}, "firefox": {"firefox.exe", `Mozilla Firefox`}}[browserKey(app)]
	if !ok {
		return ""
	}
	var paths []string
	for _, h := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, e := registry.OpenKey(h, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+spec[0], registry.QUERY_VALUE)
		if e == nil {
			p, _, _ := k.GetStringValue("")
			k.Close()
			paths = append(paths, strings.Trim(p, "\""))
		}
	}
	for _, root := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		paths = append(paths, filepath.Join(os.Getenv(root), spec[1], spec[0]))
	}
	for _, p := range paths {
		if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || !strings.EqualFold(filepath.Base(p), spec[0]) {
			continue
		}
		if info, e := os.Stat(p); e == nil && info.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
func findWindow(name string) (windowRef, bool) {
	names := strings.Split(processNames(name), ",")
	for _, w := range screenWindows() {
		for _, n := range names {
			if appKey(w.App) == appKey(n) {
				return w, true
			}
		}
	}
	return windowRef{}, false
}
func launchGoal(ctx context.Context, d *desktopTools, g goal) (windowRef, error) {
	var none windowRef
	if !validApp(g.App) || !d.enabled.Load() {
		return none, errInteraction
	}
	if g.URL == "" {
		if w, ok := findWindow(g.App); ok {
			user32.NewProc("SetForegroundWindow").Call(w.Handle)
			return w, nil
		}
	}
	var err error
	if browserKey(g.App) != "" {
		path := browserPath(g.App)
		if path == "" {
			return none, errors.New("I couldn't locate " + g.App + " in Windows App Paths or its standard install folders.")
		}
		var args []string
		if g.URL != "" {
			if !publicLink(g.URL) {
				return none, errors.New("Choose a public HTTPS site.")
			}
			args = []string{g.URL}
		}
		if ctx.Err() != nil || !d.enabled.Load() {
			return none, errors.New("Agent stopped.")
		}
		cmd := exec.Command(path, args...)
		err = cmd.Start()
		if err == nil {
			go cmd.Wait()
		}
	} else if appKey(g.App) == "applemusic" {
		err = openPackaged(ctx, d, "Apple Music")
	} else {
		step := desktopStep{ID: "shortcut", Name: g.App, Label: g.App}
		for _, x := range shortcuts {
			if strings.EqualFold(x.Label, g.App) && x.URL == "" {
				step = x.desktopStep
				break
			}
		}
		err = d.execute(ctx, step)
	}
	if err != nil {
		return none, err
	}
	end := time.Now().Add(14 * time.Second)
	for time.Now().Before(end) {
		select {
		case <-ctx.Done():
			return none, ctx.Err()
		case <-time.After(280 * time.Millisecond):
		}
		if w, ok := findWindow(g.App); ok {
			return w, nil
		}
	}
	return none, errors.New("Windows received the launch request but I couldn't verify a visible " + g.App + " window. Check Start or the taskbar.")
}
func windowsDriver(d *desktopTools) *driver {
	return &driver{
		launch:  func(ctx context.Context, g goal) (windowRef, error) { return launchGoal(ctx, d, g) },
		observe: observeApp,
		press: func(ctx context.Context, w windowRef, label, contact string) error {
			if _, _, e := clientSize(w); e != nil {
				return e
			}
			routine := contact == "" && applePlayer(w) && routineMusicControl(label)
			if !routine {
				if err := confirmAction(ctx, d, "Press this visible control once?\n\n"+contact+" "+w.App+" · "+label+"\n"+w.Title); err != nil {
					return err
				}
			}
			if _, _, e := clientSize(w); e != nil {
				return e
			}
			if callButton.MatchString(label) {
				if contact == "" {
					return errInteraction
				}
				v, e := observeApp(ctx, w, goal{Contact: contact})
				if e != nil || !v.Contact || v.Calling {
					return errors.New("Could not verify the contact. No call started.")
				}
			}
			_, _, err := runInteraction(ctx, interaction{App: w.App, Action: "click", Target: label}, w, true)
			return err
		},
		media: func(ctx context.Context, app, action string) bool {
			return control(ctx, desktopStep{ID: "playback", Name: action, Profile: app}) == nil
		},
	}
}
