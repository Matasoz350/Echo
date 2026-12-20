package main

import (
	"os/exec"
	"testing"
)

// Parse without running any desktop actions on the build machine.
func TestControlScriptSyntax(t *testing.T) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; [void][scriptblock]::Create([IO.File]::ReadAllText((Resolve-Path './controls.ps1').Path))")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}
