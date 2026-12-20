package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	webview "github.com/jchv/go-webview2"
)

//go:embed index.html
var page string

//go:embed app.js
var script string

//go:embed style.css
var style string
var version = "0.2.0"

func main() {
	runtime.LockOSThread()
	root := filepath.Join(os.Getenv("LOCALAPPDATA"), "Echo")
	if e := os.MkdirAll(root, 0700); e != nil {
		panic(e)
	}
	w := webview.NewWithOptions(webview.WebViewOptions{DataPath: filepath.Join(root, "webview"), AutoFocus: true, WindowOptions: webview.WindowOptions{Title: "Echo", Width: 1120, Height: 760, Center: true}})
	if w == nil {
		panic("WebView2 unavailable")
	}
	defer w.Destroy()
	w.SetSize(740, 520, webview.HintMin)
	db, e := database(filepath.Join(root, "echo.db"))
	if e != nil {
		w.SetHtml("Echo could not open its local chat database. Check your disk space and permissions.")
		w.Run()
		return
	}
	defer db.Close()
	bind := func(key string, f any) {
		if e := w.Bind(key, f); e != nil {
			panic(e)
		}
	}
	bind("darkMode", func() bool { _, err := os.Stat(filepath.Join(root, "dark-mode")); return err == nil })
	bind("setDarkMode", func(dark bool) error {
		path := filepath.Join(root, "dark-mode")
		if dark {
			return os.WriteFile(path, []byte("1"), 0600)
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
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
	bind("cancelJob", func() {
		mu.Lock()
		defer mu.Unlock()
		if stop != nil {
			stop()
		}
	})
	bind("startJob", func(kind string, c conversation) bool {
		mu.Lock()
		defer mu.Unlock()
		if stop != nil {
			return false
		}
		ctx, cancel := context.WithCancel(context.Background())
		stop = cancel
		go func() {
			e := run(ctx, kind, c, send)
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
	w.SetHtml(strings.NewReplacer("/*STYLE*/", style, "/*CATALOG*/", catalog, "/*SCRIPT*/", script, "__VERSION__", version).Replace(page))
	w.Run()
}
