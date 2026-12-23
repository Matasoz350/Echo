package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

//go:embed interact.ps1
var interactScript string

func processNames(app string) string {
	name := strings.TrimSuffix(strings.ToLower(app), ".exe")
	switch name {
	case "edge", "microsoft edge":
		return "msedge"
	case "steam":
		return "steam,steamwebhelper"
	case "visual studio code", "vs code", "vscode":
		return "code"
	case "calculator":
		return "calculatorapp,calculator"
	case "paint":
		return "mspaint"
	case "apple music":
		return "applemusic,applemusicwin"
	case "discord":
		return "discord,discordptb,discordcanary"
	case "google chrome":
		return "chrome"
	case "mozilla firefox":
		return "firefox"
	case "microsoft teams", "teams":
		return "ms-teams,teams"
	}
	return name
}

func reviewControls(ctx context.Context, d *desktopTools, steps []desktopStep) error {
	var lines []string
	for _, s := range steps {
		label := s.Label
		if s.UI.Action == "type" {
			label += fmt.Sprintf(" with %q", s.UI.Text)
		}
		lines = append(lines, label)
	}
	text := "Allow these actions once? Check the app and each control. A button can change data or send a message. Search text may be replaced.\n\n" + strings.Join(lines, "\n") + "\n\nCancel to stop."
	return confirmAction(ctx, d, text)
}

func interactWindows(ctx context.Context, i interaction) (string, bool, error) {
	return scopedInteraction(ctx, i, windowRef{})
}
func windowEnv(w windowRef) []string {
	return append(os.Environ(), fmt.Sprintf("ECHO_UI_HWND=%d", w.Handle), fmt.Sprintf("ECHO_UI_PID=%d", w.PID))
}
func scopedInteraction(ctx context.Context, i interaction, w windowRef) (string, bool, error) {
	return runInteraction(ctx, i, w, false)
}
func runInteraction(ctx context.Context, i interaction, w windowRef, visible bool) (string, bool, error) {
	if _, err := makeInteraction(i); err != nil {
		return "", false, err
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", interactScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(windowEnv(w), "ECHO_UI_APP="+processNames(i.App), "ECHO_UI_TARGET="+i.Target, "ECHO_UI_ACTION="+i.Action, "ECHO_UI_VALUE="+i.Text)
	var out []byte
	if visible && i.Action == "click" {
		out, err = visibleCommand(ctx, cmd, i, w, glide)
		if errors.Is(err, errCovered) || errors.Is(err, errCursor) || errors.Is(err, gone) {
			return "", false, err
		}
	} else {
		cmd.Env = append(cmd.Env, "ECHO_POINTER=0")
		out, err = cmd.Output()
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", false, errors.New("The control check stopped. Result unknown.")
		}
		code := -1
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		}
		reason := map[int]string{
			10: "No visible app window found. Open or restore the app first.",
			11: "The app did not expose a matching visible control. Check its label and current tab.",
			12: "Several visible controls match. Close extra windows or use a more specific label.",
			13: "This field is protected, disabled or hidden.",
			14: "The app does not expose a writable field. No keys were sent.",
			15: "The action was attempted but could not be verified. Check the app before retrying.",
			16: "This control does not expose a supported press action.",
			17: "Too many controls to identify a unique match.",
			20: "The visible control moved or changed. No click was sent.",
			18: "That field already has text. Echo left it unchanged.",
		}[code]
		if reason == "" {
			reason = "Windows could not verify the control. Check the app before retrying."
		}
		return "", false, errors.New(reason)
	}
	return controlReceipt(strings.TrimSpace(string(out)))
}
