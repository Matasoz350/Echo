package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func openLink(raw string) error {
	if !publicLink(raw) {
		return errors.New("Only public HTTPS links can be opened.")
	}
	addr, err := windows.UTF16PtrFromString(raw)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), addr, nil, nil, windows.SW_SHOWNORMAL)
}
func openFolder(path string) error {
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(dir, "explorer.exe"), path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

var readKey = user32.NewProc("GetAsyncKeyState")

func keyHeld(key uintptr) bool {
	state, _, _ := readKey.Call(key)
	return state&0x8000 != 0
}

type screenPoint struct{ X, Y int32 }

func pointer(ctx context.Context, id string) error {
	metric := user32.NewProc("GetSystemMetrics")
	width, _, _ := metric.Call(0)
	height, _, _ := metric.Call(1)
	if width < 100 || height < 100 {
		return errors.New("Display unavailable.")
	}
	x, y := int32(width/2), int32(height/2)
	if strings.Contains(id, "left") {
		x = 40
	} else if strings.Contains(id, "right") {
		x = int32(width) - 41
	}
	if strings.Contains(id, "top") {
		y = 40
	} else if strings.Contains(id, "bottom") {
		y = int32(height) - 41
	}
	get, set := user32.NewProc("GetCursorPos"), user32.NewProc("SetCursorPos")
	var from screenPoint
	if ok, _, _ := get.Call(uintptr(unsafe.Pointer(&from))); ok == 0 {
		return errors.New("Pointer unavailable.")
	}
	prev := from
	for i := 1; i <= 26; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(14 * time.Millisecond):
		}
		var current screenPoint
		ok, _, _ := get.Call(uintptr(unsafe.Pointer(&current)))
		if ok == 0 || keyHeld(1) || keyHeld(2) || keyHeld(4) || current != prev {
			return errors.New("Pointer control returned to you.")
		}
		t := float64(i) / 26
		t = t * t * (3 - 2*t)
		prev = screenPoint{from.X + int32(float64(x-from.X)*t), from.Y + int32(float64(y-from.Y)*t)}
		if ok, _, _ := set.Call(uintptr(prev.X), uintptr(prev.Y)); ok == 0 {
			return errors.New("Windows declined pointer movement.")
		}
	}
	return nil
}

func confirmAction(ctx context.Context, d *desktopTools, text string) error {
	p, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	choice, err := windows.MessageBox(0, p, windows.StringToUTF16Ptr("Echo · Agent Mode"), windows.MB_OKCANCEL|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2|windows.MB_SETFOREGROUND)
	if err != nil {
		return err
	}
	if choice != 1 || ctx.Err() != nil || !d.enabled.Load() {
		return errors.New("Cancelled.")
	}
	return nil
}
func registeredOpen(target string) error {
	value, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), value, nil, nil, windows.SW_SHOWNORMAL)
}
func extraAction(ctx context.Context, d *desktopTools, s desktopStep) error {
	switch s.ID {
	case "steam":
		return registeredOpen("steam://open/main")
	case "cs2":
		return registeredOpen("steam://rungameid/730")
	case "shutdown":
		if err := confirmAction(ctx, d, "Shut down this computer now?\n\nSave your work first. Apps will close and downloads will stop. Click OK to request shutdown or Cancel to keep working."); err != nil {
			return err
		}
		dir, err := windows.GetSystemDirectory()
		if err != nil {
			return err
		}
		cmd := exec.Command(filepath.Join(dir, "shutdown.exe"), "/s", "/t", "0")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return cmd.Run()
	case "shortcut":
		var roots []string
		for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
			if root, err := windows.KnownFolderPath(folder, 0); err == nil {
				roots = append(roots, root)
			}
		}
		path, err := matchShortcut(ctx, roots, s.Name)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if validApp(s.Name) {
				if apps, err := startApps(ctx); err == nil {
					real := resolveAppName(apps, s.Name)
					if real != s.Name {
						if link, err := matchShortcut(ctx, roots, real); err == nil {
							if err := confirmAction(ctx, d, "Open this matching Start menu shortcut?\n\n"+link); err != nil {
								return err
							}
							return registeredOpen(link)
						}
					}
				}
			}
			// Some installed games have no Start menu shortcut.
			if id, gameErr := resolveGame(ctx, steamRoots(), s.Name); gameErr == nil && ctx.Err() == nil {
				return registeredOpen("steam://rungameid/" + id)
			}
			return openPackaged(ctx, d, s.Name)
		}
		if err := confirmAction(ctx, d, "Open this Windows Start menu shortcut?\n\n"+path); err != nil {
			return err
		}
		return registeredOpen(path)
	}
	return errors.New("Unknown action.")
}

func windowsDesktop(workspace string) *desktopTools {
	d := &desktopTools{visible: visibleApp, gameStatus: steamStatus, pause: 750 * time.Millisecond, escape: func() bool { return keyHeld(0x1b) }}
	d.driver = windowsDriver(d)
	d.files = windowsFiles
	d.interact = interactWindows
	d.approveUI = func(ctx context.Context, steps []desktopStep) error { return reviewControls(ctx, d, steps) }
	d.execute = func(ctx context.Context, s desktopStep) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch s.ID {
		case "music", "account", "game", "unsupported":
			return integrated(ctx, d, s)
		case "steam", "cs2", "shortcut", "shutdown":
			return extraAction(ctx, d, s)
		}
		if s.URL != "" {
			return openLink(s.URL)
		}
		if strings.HasPrefix(s.ID, "pointer_") {
			return pointer(ctx, s.ID)
		}
		folders := map[string]*windows.KNOWNFOLDERID{"desktop": windows.FOLDERID_Desktop, "downloads": windows.FOLDERID_Downloads, "documents": windows.FOLDERID_Documents, "explorer": windows.FOLDERID_Profile}
		if folder := folders[s.ID]; folder != nil {
			path, err := windows.KnownFolderPath(folder, 0)
			if err != nil {
				return err
			}
			return openFolder(path)
		}
		if s.ID == "workspace" {
			if err := os.MkdirAll(workspace, 0700); err != nil {
				return err
			}
			return openFolder(workspace)
		}
		apps := map[string]string{"calculator": "calc.exe", "notepad": "notepad.exe", "paint": "mspaint.exe"}
		var args []string
		if s.ID == "draft" {
			dir := workspace
			if s.Desktop {
				folder, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
				if err != nil {
					return err
				}
				dir = folder
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := createDocument(dir, s.Name, s.Draft); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			args = []string{filepath.Join(dir, s.Name)}
			s.ID = "notepad"
		}
		exe, ok := apps[s.ID]
		if !ok {
			return errors.New("Unsupported app.")
		}
		system, err := windows.GetSystemDirectory()
		if err != nil {
			return err
		}
		cmd := exec.Command(filepath.Join(system, exe), args...)
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	}
	return d
}

// A process match verifies window visibility only, never the state of a game,
// account or document. Do not retry launches when Windows is slow.
func visibleApp(ctx context.Context, name string) bool {
	names := strings.Split(processNames(name), ",")
	if strings.EqualFold(name, "paint") {
		names = append(names, "mspaint")
	}
	timeout := 2600 * time.Millisecond
	if strings.EqualFold(name, "apple music") {
		timeout = 12 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		for _, w := range screenWindows() {
			for _, n := range names {
				if strings.EqualFold(w.App, n) || appKey(w.App) == appKey(n) {
					return true
				}
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return false
		case <-time.After(300 * time.Millisecond):
		}
	}
}
