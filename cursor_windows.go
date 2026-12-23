package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
	"unsafe"
)

var errCursor = errors.New("Pointer control returned to you. No further click was sent.")
var errCovered = errors.New("The target is covered or moved. Bring the app to the front and retry.")

func underPointer(w windowRef, at screenPoint) bool {
	h, _, _ := user32.NewProc("WindowFromPoint").Call(uintptr(uint32(at.X)) | uintptr(uint32(at.Y))<<32)
	root, _, _ := user32.NewProc("GetAncestor").Call(h, 2)
	return h != 0 && root == w.Handle
}
func foreground(w windowRef) bool {
	h, _, _ := user32.NewProc("GetForegroundWindow").Call()
	return h == w.Handle
}
func currentPoint() (screenPoint, bool) {
	var pt screenPoint
	ok, _, _ := user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	return pt, ok != 0
}
func retained(at screenPoint) bool {
	p, ok := currentPoint()
	return ok && p == at && !keyHeld(0x1b) && !keyHeld(1) && !keyHeld(2) && !keyHeld(4)
}
func glide(ctx context.Context, w windowRef, to screenPoint) error {
	if w.Handle != 0 {
		if _, _, e := clientSize(w); e != nil {
			return e
		}
		if !foreground(w) {
			user32.NewProc("SetForegroundWindow").Call(w.Handle)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(170 * time.Millisecond):
			}
		}
		if !foreground(w) || !underPointer(w, to) {
			return errCovered
		}
	}
	start, ok := currentPoint()
	if !ok {
		return errCursor
	}
	last := start
	set := user32.NewProc("SetCursorPos")
	for i := 1; i <= 29; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(14 * time.Millisecond):
		}
		if !retained(last) || w.Handle != 0 && !foreground(w) {
			return errCursor
		}
		t := float64(i) / 29
		t = t * t * (3 - 2*t)
		last = screenPoint{start.X + int32(float64(to.X-start.X)*t), start.Y + int32(float64(to.Y-start.Y)*t)}
		if ok, _, _ := set.Call(uintptr(last.X), uintptr(last.Y)); ok == 0 {
			return errCursor
		}
	}
	if w.Handle != 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(85 * time.Millisecond):
		}
		if !foreground(w) || !underPointer(w, to) || !retained(to) {
			return errCursor
		}
		if _, _, e := clientSize(w); e != nil {
			return e
		}
	}
	return nil
}
func clientPoint(w windowRef, x, y int) (screenPoint, error) {
	p := screenPoint{int32(x), int32(y)}
	if ok, _, _ := user32.NewProc("ClientToScreen").Call(w.Handle, uintptr(unsafe.Pointer(&p))); ok == 0 {
		return p, gone
	}
	return p, nil
}
func aimWindow(ctx context.Context, w windowRef, x, y int) error {
	pt, e := clientPoint(w, x, y)
	if e != nil {
		return e
	}
	return glide(ctx, w, pt)
}
func visibleClick(ctx context.Context, w windowRef, x, y, width, height int) error {
	p, e := clientPoint(w, x, y)
	if e != nil || !retained(p) || !foreground(w) || !underPointer(w, p) {
		return errCursor
	}
	return windowClick(ctx, w, x, y, width, height)
}

// The UI Automation worker keeps the exact element alive while the pointer
// moves. Only that element can be invoked. A changed target cancels the press.
func visibleCommand(ctx context.Context, cmd *exec.Cmd, i interaction, scope windowRef, move func(context.Context, windowRef, screenPoint) error) ([]byte, error) {
	cmd.Env = append(cmd.Env, "ECHO_POINTER=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(out)
	line, readErr := reader.ReadString('\n')
	var handle uintptr
	var pid uint32
	var pt screenPoint
	_, parseErr := fmt.Sscanf(strings.TrimPrefix(line, "\ufeff"), "aim %d %d %d %d", &handle, &pid, &pt.X, &pt.Y)
	if readErr != nil || parseErr != nil {
		in.Close()
		if e := cmd.Wait(); e != nil {
			return nil, e
		}
		return nil, errCovered
	}
	w, ok := windowInfo(handle)
	if !ok || w.PID != pid || scope.Handle != 0 && (scope.PID != pid || scope.Handle != handle) || !contains(strings.Split(processNames(i.App), ","), strings.ToLower(w.App)) {
		err = gone
	} else {
		err = move(ctx, w, pt)
	}
	if err == nil && ctx.Err() == nil {
		_, err = io.WriteString(in, "proceed\n")
	}
	in.Close()
	data, _ := io.ReadAll(io.LimitReader(reader, 2048))
	finish := cmd.Wait()
	if err != nil {
		return nil, err
	}
	return data, finish
}
