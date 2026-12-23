package main

import (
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

//go:embed memory.js
var memoryScript string

//go:embed memory_rules.js
var memoryRules string

//go:embed core.js
var coreScript string

var version = "0.21.0"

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

	defer stores.close()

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
	bind("readAutoMemory", func() (bool, error) {
		var enabled bool
		err := db.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM storage WHERE key='autoMemory' AND value='off')").Scan(&enabled)
		return enabled, err
	})
	bind("setAutoMemory", func(enabled bool) error {
		value := "off"
		if enabled {
			value = "on"
		}
		_, err := db.Exec("INSERT OR REPLACE INTO storage VALUES('autoMemory',?)", value)
		return err
	})
	bind("listNotes", func() ([]string, error) { return notes(db) })
	bind("saveFacts", func(s string) (factResult, error) { return saveFacts(db, s) })
	bind("undoFacts", func(added []savedFact) error { return undoFacts(db, added) })
	bind("getGraph", func() (memoryGraph, error) { return graph(db) })
	bind("saveNode", func(old, note, category string, links []int) error { return saveNode(db, old, note, category, links) })
	bind("moveNode", func(id int, x, y float64) error {
		_, err := db.Exec("UPDATE nodes SET x=?,y=? WHERE id=?", x, y, id)
		return err
	})
	bind("forgetNote", func(s string) error { _, err := db.Exec("DELETE FROM memories WHERE note=?", s); return err })
	folder := filepath.Join(root, "Workspace")
	bind("createDocument", func(name, body string) error { return createDocument(folder, name, body) })
	bind("openWorkspace", func() error {
		if err := os.MkdirAll(folder, 0700); err != nil {
			return err
		}
		return openFolder(folder)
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
	voice := &speechWorker{send: send}
	defer voice.close()
	bind("voiceCommand", voice.start)
	bind("listMicrophones", microphones)
	bind("hasWhisper", hasWhisper)
	bind("hasSpeakers", hasSpeakers)
	bind("readLastModel", stores.lastModel)
	bind("saveLastModel", stores.rememberModel)
	bind("floatCore", floatWindow(w))
	bind("readCore", func() string {
		var value string
		db.QueryRow("SELECT value FROM storage WHERE key='core'").Scan(&value)
		return value
	})
	bind("saveCore", func(value string) error {
		if len(value) > 2048 || !json.Valid([]byte(value)) {
			return os.ErrInvalid
		}
		_, err := db.Exec("INSERT OR REPLACE INTO storage VALUES('core',?)", value)
		return err
	})
	stores.desktop = windowsDesktop(folder)
	stores.desktop.screen = windowsScreen()
	live := &liveDisplay{capture: func() (screenFrame, error) { return renderWindow(windowRef{App: "Main screen"}) }, escape: func() bool { return keyHeld(0x1b) }, notify: send}
	defer live.close()
	stores.desktop.screen.live = live
	bind("shareDisplay", live.toggle)
	bind("toolIntent", classify)
	warmer := &preloader{}
	defer warmer.close()
	bind("warmVoice", func(model, store string) { warmer.start(stores, model, store) })
	bind("listScreenWindows", screenWindows)
	bind("screenDecision", stores.desktop.screen.gate.resolve)
	background := &jobs{run: stores.run, send: send}
	bind("enableDesktop", func(on bool) {
		stores.desktop.enabled.Store(on)
		if !on {
			background.cancel("chat")
		}
	})
	bind("openSource", openLink)
	defer background.shutdown()
	bind("startJob", background.start)
	bind("cancelJob", background.cancel)
	w.SetHtml(strings.NewReplacer("<!--LOGOS-->", logos, "/*STYLE*/", style, "/*CATALOG*/", catalog, "/*FIT*/", fitScript, "/*SCRIPT*/", script, "/*MEMORY*/", memoryRules+"\n"+memoryScript+"\n"+coreScript, "__VERSION__", version).Replace(page))
	w.Run()
}
