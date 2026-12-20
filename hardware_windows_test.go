package main

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsInventory(t *testing.T) {
	if unsafe.Sizeof(adapterDesc1{}) != 312 {
		t.Fatal("unexpected DXGI_ADAPTER_DESC1 layout")
	}
	t.Setenv("OLLAMA_MODELS", t.TempDir())
	pc := inspectMachine()
	if pc.Threads < 1 || pc.RAM == 0 || pc.Available > pc.RAM || pc.CPU == "" {
		t.Fatal("missing or inconsistent processor or memory data")
	}
	for _, g := range pc.GPUs {
		if g.Name == "" {
			t.Fatal("empty graphics adapter name")
		}
	}
	for _, d := range pc.Drives {
		if d.Drive == pc.ModelDrive && d.Known && d.Free <= d.Total && d.Total > 0 {
			return
		}
	}
	t.Fatal("model volume not detected")
}

func TestDisplayScale(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	width, height := configureDPI()
	if width == 0 || height == 0 {
		t.Fatal("missing screen dimensions")
	}
	get := user32.NewProc("GetThreadDpiAwarenessContext")
	equal := user32.NewProc("AreDpiAwarenessContextsEqual")
	if get.Find() == nil && equal.Find() == nil {
		ctx, _, _ := get.Call()
		ok, _, _ := equal.Call(ctx, ^uintptr(3))
		if ok == 0 {
			t.Fatal("per-monitor v2 DPI awareness not set")
		}
	}
}
