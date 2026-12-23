package main

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gdi              = windows.NewLazySystemDLL("gdi32.dll")
	gone             = errors.New("The selected window is closed, minimized or unavailable. Restore it and choose Screen again.")
	unavailableFrame = errors.New("Windows could not capture that window. Some apps block capture or render a blank image.")
	captureLock      sync.Mutex
)

func windowInfo(h uintptr) (windowRef, bool) { return inspectWindow(h, false) }
func inspectWindow(h uintptr, launchOnly bool) (windowRef, bool) {
	hwnd := windows.HWND(h)
	if h == 0 || !windows.IsWindowVisible(hwnd) {
		return windowRef{}, false
	}
	if minimized, _, _ := user32.NewProc("IsIconic").Call(h); minimized != 0 {
		return windowRef{}, false
	}
	var pid uint32
	if _, e := windows.GetWindowThreadProcessId(hwnd, &pid); e != nil || pid == uint32(os.Getpid()) || pid == 0 {
		return windowRef{}, false
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return windowRef{}, false
	}
	defer windows.CloseHandle(proc)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &size) != nil {
		return windowRef{}, false
	}
	app := filepath.Base(windows.UTF16ToString(buf[:size]))
	app = strings.TrimSuffix(app, filepath.Ext(app))
	if launchOnly && appKey(app) == "nordpass" {
		return windowRef{h, pid, app, ""}, true
	}
	if !validApp(app) {
		return windowRef{}, false
	}
	n, _, _ := user32.NewProc("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return windowRef{}, false
	}
	title := windows.UTF16ToString(buf[:n])
	if sensitiveControl.MatchString(title) {
		return windowRef{}, false
	}
	return windowRef{h, pid, app, title}, true
}

var launchedWindowCallback = windows.NewCallback(func(h uintptr, p unsafe.Pointer) uintptr {
	found := (*bool)(p)
	if w, ok := inspectWindow(h, true); ok && appKey(w.App) == "nordpass" {
		*found = true
		return 0
	}
	return 1
})

func nordPassVisible() bool {
	found := false
	windows.EnumWindows(launchedWindowCallback, unsafe.Pointer(&found))
	return found
}

var windowCallback = windows.NewCallback(func(h uintptr, p unsafe.Pointer) uintptr {
	list := (*[]windowRef)(p)
	if w, ok := windowInfo(h); ok {
		*list = append(*list, w)
	}
	return 1
})

func screenWindows() []windowRef {
	list := []windowRef{}
	windows.EnumWindows(windowCallback, unsafe.Pointer(&list))
	return list
}
func clientSize(w windowRef) (int, int, error) {
	current, ok := windowInfo(w.Handle)
	if !ok || current.PID != w.PID || current.App != w.App {
		return 0, 0, gone
	}
	var rect [4]int32
	result, _, _ := user32.NewProc("GetClientRect").Call(w.Handle, uintptr(unsafe.Pointer(&rect)))
	width, height := int(rect[2]), int(rect[3])
	if result == 0 || width < 80 || height < 50 || width > 8192 || height > 8192 || width*height > 20000000 {
		return 0, 0, gone
	}
	return width, height, nil
}

// PrintWindow can block in the owner. Never block the app event loop, and
// permit at most one outstanding capture even if a target is unresponsive.
func snapshot(ctx context.Context, w windowRef) (screenFrame, error) {
	if !captureLock.TryLock() {
		return screenFrame{}, errors.New("Still waiting for the previous window to respond.")
	}
	type result struct {
		frame screenFrame
		err   error
	}
	done := make(chan result, 1)
	go func() {
		f, e := renderWindow(w)
		captureLock.Unlock()
		done <- result{f, e}
	}()
	select {
	case <-ctx.Done():
		return screenFrame{}, ctx.Err()
	case <-time.After(6 * time.Second):
		return screenFrame{}, errors.New("The chosen window took too long to respond.")
	case r := <-done:
		return r.frame, r.err
	}
}

type bitmapHeader struct {
	Size                   uint32
	Width, Height          int32
	Planes, Bits           uint16
	Compression, SizeImage uint32
	X, Y                   int32
	Used, Important        uint32
}

func captureSize(win windowRef) (int, int, error) {
	if !isMonitor(win) {
		return clientSize(win)
	}
	metric := user32.NewProc("GetSystemMetrics")
	x, _, _ := metric.Call(0)
	y, _, _ := metric.Call(1)
	if x < 80 || y < 50 || x > 8192 || y > 8192 || x*y > 36000000 {
		return 0, 0, unavailableFrame
	}
	return int(x), int(y), nil
}
func renderWindow(win windowRef) (screenFrame, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, h, e := captureSize(win)
	if e != nil {
		return screenFrame{}, e
	}
	dc, _, _ := user32.NewProc("GetDC").Call(win.Handle)
	if dc == 0 {
		return screenFrame{}, unavailableFrame
	}
	defer user32.NewProc("ReleaseDC").Call(win.Handle, dc)
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	if mem == 0 {
		return screenFrame{}, unavailableFrame
	}
	defer gdi.NewProc("DeleteDC").Call(mem)
	bmp, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(w), uintptr(h))
	if bmp == 0 {
		return screenFrame{}, unavailableFrame
	}
	defer gdi.NewProc("DeleteObject").Call(bmp)
	selectObj := gdi.NewProc("SelectObject")
	old, _, _ := selectObj.Call(mem, bmp)
	if old == 0 {
		return screenFrame{}, unavailableFrame
	}
	// PW_CLIENTONLY | PW_RENDERFULLCONTENT. Never fall back to the desktop.
	var ok uintptr
	if isMonitor(win) {
		ok, _, _ = gdi.NewProc("BitBlt").Call(mem, 0, 0, uintptr(w), uintptr(h), dc, 0, 0, 0x40cc0020)
	} else {
		ok, _, _ = user32.NewProc("PrintWindow").Call(win.Handle, mem, 3)
	}
	selectObj.Call(mem, old)
	if ok == 0 {
		return screenFrame{}, unavailableFrame
	}
	header := bitmapHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, Bits: 32}
	pixels := make([]byte, w*h*4)
	rows, _, _ := gdi.NewProc("GetDIBits").Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&header)), 0)
	if rows != uintptr(h) {
		return screenFrame{}, unavailableFrame
	}
	if width, height, err := captureSize(win); err != nil || width != w || height != h {
		return screenFrame{}, gone
	}
	scale := max(1440, w, h)
	dw, dh := w*1440/scale, h*1440/scale
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	lo, hi := 765, 0
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			at := (y*h/dh*w + x*w/dw) * 4
			p := pixels[at : at+3]
			v := int(p[0]) + int(p[1]) + int(p[2])
			lo, hi = min(lo, v), max(hi, v)
			off := (y*dw + x) * 4
			dst.Pix[off], dst.Pix[off+1], dst.Pix[off+2], dst.Pix[off+3] = p[2], p[1], p[0], 255
		}
	}
	if hi-lo < 12 {
		return screenFrame{}, unavailableFrame
	}
	return screenFrame{dst, w, h}, nil
}

// Send the approved point only to a child of the selected window. No system
// mouse movement, simulated global input, or fallback to another window.
func windowClick(ctx context.Context, w windowRef, x, y, width, height int) error {
	cw, ch, e := clientSize(w)
	if e != nil || cw != width || ch != height || x < 0 || y < 0 || x >= cw || y >= ch {
		return gone
	}
	h := w.Handle
	pt := screenPoint{int32(x), int32(y)}
	pack := func() uintptr { return uintptr(uint16(pt.X)) | uintptr(uint16(pt.Y))<<16 }
	for i := 0; i < 10; i++ {
		// POINT is two 32-bit LONGs passed by value on x64. Only the
		// mouse messages below use the two 16-bit halves of LPARAM.
		point := uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
		child, _, _ := user32.NewProc("ChildWindowFromPointEx").Call(h, point, 7)
		if child == 0 || child == h {
			break
		}
		user32.NewProc("MapWindowPoints").Call(h, child, uintptr(unsafe.Pointer(&pt)), 1)
		h = child
	}
	root, _, _ := user32.NewProc("GetAncestor").Call(h, 2)
	if root != w.Handle || pt.X < 0 || pt.Y < 0 {
		return gone
	}
	if _, _, err := clientSize(w); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Managed buttons can discard synthetic mouse-up messages when the real
	// pointer is elsewhere. Activate that exact control without moving the cursor.
	var buf [256]uint16
	user32.NewProc("GetClassNameW").Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	class := strings.ToLower(windows.UTF16ToString(buf[:]))
	if class == "button" || strings.HasPrefix(class, "windowsforms") && strings.Contains(class, ".button.") {
		var result uintptr
		ok, _, _ := user32.NewProc("SendMessageTimeoutW").Call(h, 0xF5, 0, 0, 2, 2000, uintptr(unsafe.Pointer(&result)))
		if ok == 0 {
			return errors.New("The button did not acknowledge the press. Check the app before retrying.")
		}
		return nil
	}
	post := user32.NewProc("PostMessageW")
	post.Call(h, 0x200, 0, pack())
	down, _, _ := post.Call(h, 0x201, 1, pack())
	if down == 0 {
		return errors.New("The app rejected the click.")
	}
	up, _, _ := post.Call(h, 0x202, 0, pack())
	if up == 0 {
		return errors.New("Windows could not confirm delivery of the click.")
	}
	return nil
}
func windowsScreen() *screenTools {
	return &screenTools{capture: snapshot, aim: aimWindow, click: visibleClick, settle: 950 * time.Millisecond,
		fill: func(ctx context.Context, w windowRef, i interaction) (string, bool, error) {
			if _, _, err := clientSize(w); err != nil {
				return "", false, err
			}
			return scopedInteraction(ctx, i, w)
		}}
}
