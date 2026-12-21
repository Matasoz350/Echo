package main

import (
	"errors"
	"sync/atomic"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

// Run before creating the first window. PMv2 lets WebView2 rasterize text
// at the current display's pixel density instead of stretching a bitmap.
func configureDPI() (uint, uint) {
	const pmv2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	enabled := uintptr(0)
	for _, name := range []string{"SetProcessDpiAwarenessContext", "SetThreadDpiAwarenessContext"} {
		p := user32.NewProc(name)
		if p.Find() == nil {
			if result, _, _ := p.Call(pmv2); result != 0 {
				enabled = result
			}
		}
	}
	if enabled == 0 {
		user32.NewProc("SetProcessDPIAware").Call()
	}
	dpi := uint(96)
	get := user32.NewProc("GetDpiForSystem")
	if get.Find() == nil {
		if d, _, _ := get.Call(); d > 0 {
			dpi = uint(d)
		}
	}
	metrics := user32.NewProc("GetSystemMetrics")
	width, _, _ := metrics.Call(0)
	height, _, _ := metrics.Call(1)
	return min(1120*dpi/96, uint(width)*94/100), min(760*dpi/96, uint(height)*88/100)
}

var floating atomic.Bool

func trackDPI(w webview.WebView) {
	hwnd := uintptr(w.Window())
	limits := func(dpi int) {
		if floating.Load() {
			w.SetSize(340*dpi/96, 420*dpi/96, webview.HintMin)
			return
		}
		w.SetSize(700*dpi/96, 480*dpi/96, webview.HintMin)
	}
	limits(96)
	get := user32.NewProc("GetDpiForWindow")
	if get.Find() == nil {
		if d, _, _ := get.Call(hwnd); d > 0 {
			limits(int(d))
		}
	}
	common := windows.NewLazySystemDLL("comctl32.dll")
	subclass := common.NewProc("SetWindowSubclass")
	next := common.NewProc("DefSubclassProc")
	if subclass.Find() != nil || next.Find() != nil {
		return
	}
	position := user32.NewProc("SetWindowPos")
	copyRect := windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory")
	if copyRect.Find() != nil {
		return
	}
	callback := windows.NewCallback(func(h, msg, wp, lp, id, data uintptr) uintptr {
		if msg == 0x02E0 && lp != 0 { // WM_DPICHANGED supplies a suggested physical screen rectangle.
			var rect windows.Rect
			copyRect.Call(uintptr(unsafe.Pointer(&rect)), lp, unsafe.Sizeof(rect))
			limits(int(wp & 0xffff))
			position.Call(h, 0, uintptr(rect.Left), uintptr(rect.Top), uintptr(rect.Right-rect.Left), uintptr(rect.Bottom-rect.Top), 0x14)
			return 0
		}
		result, _, _ := next.Call(h, msg, wp, lp)
		return result
	})
	subclass.Call(hwnd, callback, 1, 0)
}

// Keep one WebView and its running tasks when switching between layouts.
func floatWindow(w webview.WebView) func(bool) error {
	h := uintptr(w.Window())
	var before windows.Rect
	var maximized bool
	return func(on bool) error {
		if on == floating.Load() {
			return nil
		}
		dpi := 96
		if proc := user32.NewProc("GetDpiForWindow"); proc.Find() == nil {
			if n, _, _ := proc.Call(h); n != 0 {
				dpi = int(n)
			}
		}
		show := user32.NewProc("ShowWindow")
		z := ^uintptr(1)
		if on {
			zoom, _, _ := user32.NewProc("IsZoomed").Call(h)
			maximized = zoom != 0
			if maximized {
				show.Call(h, 9)
			}
			if ok, _, _ := user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&before))); ok == 0 {
				return errors.New("Could not read Echo's window size.")
			}
		}
		r := before
		if on {
			z = ^uintptr(0)
			r.Left = max(r.Left, r.Right-int32(405*dpi/96))
			r.Bottom = r.Top + min(r.Bottom-r.Top, int32(545*dpi/96))
			w.SetSize(340*dpi/96, 420*dpi/96, webview.HintMin)
		} else {
			w.SetSize(700*dpi/96, 480*dpi/96, webview.HintMin)
		}
		floating.Store(on)
		if ok, _, _ := user32.NewProc("SetWindowPos").Call(h, z, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x0040); ok == 0 {
			floating.Store(!on)
			return errors.New("Could not change window size.")
		}
		if !on && maximized {
			show.Call(h, 3)
		}
		return nil
	}
}
