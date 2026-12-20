package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func driveSpace(drive string, required int64) error {
	if !drivePattern.MatchString(drive) {
		return errors.New("Choose a local drive.")
	}
	p, _ := windows.UTF16PtrFromString(drive + `\`)
	if windows.GetDriveType(p) != windows.DRIVE_FIXED {
		return errors.New("Selected drive is unavailable.")
	}
	var free uint64
	if e := windows.GetDiskFreeSpaceEx(p, &free, nil, nil); e != nil {
		return e
	}
	if required < 0 || free <= 256<<20 || uint64(required) > free-(256<<20) {
		return fmt.Errorf("Not enough space on %s. Choose a different drive.", drive)
	}
	return nil
}
func managedPath(drive string) string {
	if !drivePattern.MatchString(drive) {
		return ""
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ""
	}
	return filepath.Join(drive+`\`, "Echo Models", user.User.Sid.String())
}
func ollamaPath() (string, error) {
	for _, base := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles")} {
		candidate := filepath.Join(base, "Ollama", "ollama.exe")
		if info, e := os.Stat(candidate); filepath.IsAbs(candidate) && e == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	if p, e := exec.LookPath("ollama.exe"); e == nil && filepath.IsAbs(p) {
		return p, nil
	}
	return "", errors.New("Install Ollama for Windows or choose the Ollama default folder.")
}
func launchStore(ctx context.Context, drive string, create bool) (endpoint, error) {
	dir := managedPath(drive)
	if dir == "" {
		return endpoint{}, errors.New("Invalid local folder.")
	}
	exe, e := ollamaPath()
	if e != nil {
		return endpoint{}, e
	}
	if create {
		if e = os.MkdirAll(dir, 0700); e != nil {
			return endpoint{}, e
		}
	}
	resolved, e := filepath.EvalSymlinks(dir)
	if e != nil || !strings.EqualFold(resolved, dir) {
		return endpoint{}, errors.New("Model folder is missing or redirected. Check the drive.")
	}
	return startServer(ctx, exe, dir)
}

// Keep each store on a private loopback port. A kill-on-close Windows job
// owns only the server and runners started by this Echo process.
func startServer(ctx context.Context, exe, dir string) (endpoint, error) {
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return endpoint{}, e
	}
	address := listener.Addr().String()
	defer listener.Close()
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return endpoint{}, e
	}
	limit := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limit.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limit)), uint32(unsafe.Sizeof(limit))); e != nil {
		windows.CloseHandle(job)
		return endpoint{}, e
	}
	cmd := exec.Command(exe, "serve")
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "OLLAMA_HOST="+address, "OLLAMA_MODELS="+dir, "OLLAMA_NO_CLOUD=1", "OLLAMA_KEEP_ALIVE=30s")
	listener.Close()
	if e = cmd.Start(); e != nil {
		windows.CloseHandle(job)
		return endpoint{}, e
	}
	process, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if e == nil {
		e = windows.AssignProcessToJobObject(job, process)
		windows.CloseHandle(process)
	}
	if e != nil {
		cmd.Process.Kill()
		cmd.Wait()
		windows.CloseHandle(job)
		return endpoint{}, e
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	ep := endpoint{folder: dir, address: address, done: done, close: func() { windows.CloseHandle(job) }}
	timeout, cancel := context.WithTimeout(ep.context(ctx), 25*time.Second)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			ep.close()
			return endpoint{}, errors.New("Ollama could not start for this drive. Check folder permissions.")
		case <-timeout.Done():
			ep.close()
			return endpoint{}, errors.New("Ollama did not start in time.")
		case <-ticker.C:
			if _, e = inventory(timeout); e == nil && ep.alive() {
				return ep, nil
			}
		}
	}
}
