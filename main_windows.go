package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	webview "github.com/jchv/go-webview2"
)

//go:embed index.html
var page string

//go:embed fit.js
var fitScript string

//go:embed app.js
var script string

//go:embed style.css
var style string

//go:embed logos.svg
var logos string
var version = "0.6.0"

// Older Windows versions ignore unsupported caption attributes.
func darkCaption(hwnd uintptr) {
	proc := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if proc.Find() != nil {
		return
	}
	for _, attr := range []struct {
		id    uintptr
		value uint32
	}{{20, 1}, {35, 0}, {36, 0xffffff}} {
		proc.Call(hwnd, attr.id, uintptr(unsafe.Pointer(&attr.value)), 4)
	}
}

func main() {
	runtime.LockOSThread()
	width, height := configureDPI()
	root := filepath.Join(os.Getenv("LOCALAPPDATA"), "Echo")
	if e := os.MkdirAll(root, 0700); e != nil {
		panic(e)
	}
	w := webview.NewWithOptions(webview.WebViewOptions{DataPath: filepath.Join(root, "webview"), AutoFocus: true, WindowOptions: webview.WindowOptions{Title: "Echo", Width: width, Height: height, Center: true}})
	if w == nil {
		panic("WebView2 unavailable")
	}
	defer w.Destroy()
	darkCaption(uintptr(w.Window()))
	trackDPI(w)
	db, e := database(filepath.Join(root, "echo.db"))
	if e != nil {
		w.SetHtml("Echo could not open its local chat database. Check your disk space and permissions.")
		w.Run()
		return
	}
	defer db.Close()
	stores, err := setupStorage(db, defaultFolder())
	if err != nil {
		w.SetHtml("Storage settings could not be opened.")
		w.Run()
		return
	}
	stores.launch = launchStore
	stores.checkSpace = driveSpace
	var tasks sync.WaitGroup
	defer stores.close()
	defer tasks.Wait()
	bind := func(key string, f any) {
		if e := w.Bind(key, f); e != nil {
			panic(e)
		}
	}
	bind("getPreference", stores.preference)
	bind("savePreference", stores.prefer)
	var scanning sync.Mutex
	bind("scanHardware", func() {
		if !scanning.TryLock() {
			return
		}
		go func() {
			defer scanning.Unlock()
			b, _ := json.Marshal(inspectMachine())
			w.Dispatch(func() { w.Eval("window.setHardware(" + string(b) + ")") })
		}()
	})
	bind("loadChats", func() ([]conversation, error) { return history(db) })
	bind("saveChat", func(c conversation) error { return save(db, c) })
	bind("removeChat", func(id string) error { _, e := db.Exec("DELETE FROM chats WHERE id=?", id); return e })
	bind("getOllama", func() error {
		return exec.Command(filepath.Join(os.Getenv("WINDIR"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", "https://ollama.com/download/windows").Start()
	})
	send := func(v event) {
		b, _ := json.Marshal(v)
		w.Dispatch(func() { w.Eval("window.receive(" + string(b) + ")") })
	}
	var mu sync.Mutex
	var stop context.CancelFunc
	defer func() {
		mu.Lock()
		if stop != nil {
			stop()
		}
		mu.Unlock()
	}()
	bind("cancelJob", func() {
		mu.Lock()
		defer mu.Unlock()
		if stop != nil {
			stop()
		}
	})
	bind("startJob", func(kind string, c task) bool {
		mu.Lock()
		defer mu.Unlock()
		if stop != nil {
			return false
		}
		ctx, cancel := context.WithCancel(context.Background())
		stop = cancel
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			e := stores.run(ctx, kind, c, send)
			result := event{Kind: "done"}
			if ctx.Err() != nil {
				result.Kind = "stopped"
			} else if e != nil {
				result.Kind = "failed"
				result.Text = e.Error()
			}
			cancel()
			mu.Lock()
			stop = nil
			mu.Unlock()
			send(result)
		}()
		return true
	})
	w.SetHtml(strings.NewReplacer("<!--LOGOS-->", logos, "/*STYLE*/", style, "/*CATALOG*/", catalog, "/*FIT*/", fitScript, "/*SCRIPT*/", script, "__VERSION__", version).Replace(page))
	w.Run()
}
