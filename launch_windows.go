package main

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func findProgram(name string) string {
	key := appKey(name)
	if key == "" {
		return ""
	}
	var paths []string
	for _, h := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		root, err := registry.OpenKey(h, `Software\Microsoft\Windows\CurrentVersion\App Paths`, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		keys, _ := root.ReadSubKeyNames(-1)
		for _, sub := range keys {
			if !strings.EqualFold(filepath.Ext(sub), ".exe") || appKey(sub[:len(sub)-4]) != key {
				continue
			}
			k, e := registry.OpenKey(root, sub, registry.QUERY_VALUE)
			if e != nil {
				continue
			}
			path, _, _ := k.GetStringValue("")
			k.Close()
			paths = append(paths, strings.Trim(path, "\""))
		}
		root.Close()
	}
	// Also cover per-user installations with no shortcut and no App Paths key.
	if key == "nordpass" {
		name = "NordPass"
	}
	if filepath.Base(name) != name || strings.ContainsAny(name, `\/:*?"<>|`) {
		return ""
	}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("LOCALAPPDATA")} {
		paths = append(paths, filepath.Join(root, name, name+".exe"))
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || !strings.EqualFold(filepath.Ext(path), ".exe") || appKey(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))) != key {
			continue
		}
		if info, e := os.Stat(path); e == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}
func launchInstalled(ctx context.Context, d *desktopTools, name string) error {
	var roots []string
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
		if root, e := windows.KnownFolderPath(folder, 0); e == nil {
			roots = append(roots, root)
		}
	}
	path, _ := matchShortcut(ctx, roots, name)
	if path == "" {
		for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop} {
			dir, e := windows.KnownFolderPath(folder, 0)
			if e != nil || strings.HasPrefix(dir, `\\`) {
				continue
			}
			entries, _ := os.ReadDir(dir)
			for _, f := range entries {
				if f.Type().IsRegular() && namedLink(f.Name(), name) {
					path = filepath.Join(dir, f.Name())
					break
				}
			}
			if path != "" {
				break
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if path == "" {
		path = findProgram(name)
	}
	if path == "" {
		return openPackaged(ctx, d, name)
	}
	if err := confirmAction(ctx, d, "Open this installed app?\n\n"+path); err != nil {
		return err
	}
	return registeredOpen(path)
}

// Check a launched website through the foreground browser, without reading
// the user's other windows or using their page title as proof of the host.
func verifyWebsite(ctx context.Context, raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Path != "/" || u.RawQuery != "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(350 * time.Millisecond):
		}
		h, _, _ := user32.NewProc("GetForegroundWindow").Call()
		w, ok := windowInfo(h)
		if !ok {
			continue
		}
		switch strings.ToLower(w.App) {
		case "chrome", "brave", "firefox", "msedge", "opera", "vivaldi":
		default:
			continue
		}
		v, e := observeApp(ctx, w, goal{URL: raw})
		if e == nil && foreground(w) && strings.EqualFold(strings.TrimPrefix(v.Host, "www."), strings.TrimPrefix(u.Hostname(), "www.")) {
			return w.App
		}
	}
	return ""
}

// Verify the package family before permitting routine music transport
// without asking for a second approval.
func applePlayer(w windowRef) bool {
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, w.PID)
	if e != nil {
		return false
	}
	defer windows.CloseHandle(h)
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackageFamilyName")
	if proc.Find() != nil {
		return false
	}
	var buf [256]uint16
	size := uint32(len(buf))
	status, _, _ := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&buf[0])))
	if status != 0 {
		return false
	}
	id := strings.ToLower(windows.UTF16ToString(buf[:]))
	return id == "appleinc.applemusicwin_nzyj5cx40ttqa" || id == "appleinc.applemusic_nzyj5cx40ttqa"
}
