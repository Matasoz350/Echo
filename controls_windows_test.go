package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Parse without running any desktop actions on the build machine.
func TestControlScriptSyntax(t *testing.T) {
	for _, file := range []string{"observe.ps1", "controls.ps1", "interact.ps1", "voice.ps1"} {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; [void][scriptblock]::Create([IO.File]::ReadAllText((Resolve-Path './"+file+"').Path))")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
}

// Exercise the actual embedded worker against a disposable test window.
// The button writes what the independent app saw, instead of trusting receipts.
func TestWindowInteraction(t *testing.T) {
	dir := t.TempDir()
	name := fmt.Sprintf("EchoControlTest%d", os.Getpid())
	path := filepath.Join(dir, name+".exe")
	code := `
$ErrorActionPreference='Stop'
Add-Type -OutputAssembly $env:ECHO_TEST_EXE -OutputType WindowsApplication -ReferencedAssemblies System.Windows.Forms,System.Drawing -TypeDefinition @'
using System;
using System.IO;
using System.Windows.Forms;
public static class EchoControlTest {
 [STAThread] public static void Main(){
  var f = new Form { AutoScaleMode=AutoScaleMode.None, Text="Echo test window", Width=380, Height=220 };
  var caption = new Label {Text="Search",Left=15, Top=15,Width=70,TabIndex=0};
  var field = new TextBox { AccessibleName="Search", Left=90, Top=15, Width=220,TabIndex=1 };
  var button = new Button { Text="Check", AccessibleName="Check", Left=15, Top=60 };
  f.Controls.Add(caption); f.Controls.Add(field); f.Controls.Add(button);
  button.Click += delegate {File.WriteAllText("result.txt",field.Text);};
  f.Shown += delegate {File.WriteAllText("ready.txt","ready");};
  Application.Run(f);
 }
}
'@
`
	build := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", code)
	build.Env = append(os.Environ(), "ECHO_TEST_EXE="+path)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("fixture build: %v %s", err, out)
	}
	fixture := exec.Command(path)
	fixture.Dir = dir
	if err := fixture.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { fixture.Process.Kill(); fixture.Wait() }()
	waitFile := func(file string) string {
		for i := 0; i < 60; i++ {
			if v, err := os.ReadFile(filepath.Join(dir, file)); err == nil && len(v) > 0 {
				return string(v)
			}
			time.Sleep(100 * time.Millisecond)
		}
		return ""
	}
	if waitFile("ready.txt") != "ready" {
		t.Fatal("fixture did not start")
	}
	inspect := func() {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `
 Add-Type -AssemblyName UIAutomationClient
 Add-Type -AssemblyName UIAutomationTypes
 $win=[System.Windows.Automation.AutomationElement]::FromHandle((Get-Process -Id $env:ECHO_FIXTURE_PID).MainWindowHandle)
 $win.FindAll([System.Windows.Automation.TreeScope]::Descendants,[System.Windows.Automation.Condition]::TrueCondition) | ForEach-Object {$i=$_.Current; Write-Output ("Fixture item "+$i.ClassName+" / "+$i.Name+" / "+$i.AutomationId+" / "+$i.ControlType.Id+" hidden "+$i.IsOffscreen+" enabled "+$i.IsEnabled+" password "+$i.IsPassword)}
 `)
		cmd.Env = append(os.Environ(), fmt.Sprintf("ECHO_FIXTURE_PID=%d", fixture.Process.Pid))
		data, _ := cmd.CombinedOutput()
		t.Log(string(data))
		probe := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", interactScript)
		probe.Env = append(os.Environ(), "ECHO_UI_APP="+name, "ECHO_UI_TARGET=Check", "ECHO_UI_ACTION=type", "ECHO_UI_VALUE=probe")
		log, err := probe.CombinedOutput()
		t.Logf("Fixture probe %v %s", err, log)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	var picked windowRef
	// The Shown event can arrive before EnumWindows exposes the fixture.
	for attempt := 0; attempt < 50 && picked.Handle == 0; attempt++ {
		for _, w := range screenWindows() {
			if w.PID == uint32(fixture.Process.Pid) {
				picked = w
				break
			}
		}
		if picked.Handle == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if picked.Handle == 0 {
		t.Fatal("test window missing from screen picker")
	}
	view, e := observeApp(ctx, picked, goal{})
	if e != nil {
		t.Fatal("Inspector failed", e)
	}
	found := false
	for _, c := range view.Controls {
		if c.Label == "Check" {
			found = true
		}
	}
	if !found {
		t.Fatal("Inspector missed test button", view)
	}
	before, err := snapshot(ctx, picked)
	if err != nil {
		t.Fatal("window capture", err)
	}
	const text = "Žalia + {test} & 12"
	_, ok, err := scopedInteraction(ctx, interaction{App: name, Action: "type", Target: "Search", Text: text}, picked)
	if err != nil || !ok {
		inspect()
		t.Fatal("type", ok, err)
	}
	after, err := snapshot(ctx, picked)
	if err != nil {
		t.Fatal("recapture", err)
	}
	a, _ := before.encode()
	b, _ := after.encode()
	if a == b {
		t.Fatal("window image did not change after typing")
	}
	if err := windowClick(ctx, picked, 48, 70, after.width, after.height); err != nil {
		t.Fatal(err)
	}
	if got := waitFile("result.txt"); got != text {
		inspect()
		t.Fatalf("visual click result %q (%d x %d)", got, after.width, after.height)
	}
	if err := os.Remove(filepath.Join(dir, "result.txt")); err != nil {
		t.Fatal(err)
	}
	// Exercise the real two-way pointer protocol without moving a CI host's mouse.
	worker := func(move func(context.Context, windowRef, screenPoint) error) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", interactScript)
		cmd.Env = append(windowEnv(picked), "ECHO_UI_APP="+name, "ECHO_UI_TARGET=Check", "ECHO_UI_ACTION=click")
		return visibleCommand(ctx, cmd, interaction{App: name, Action: "click", Target: "Check"}, picked, move)
	}
	if _, e := worker(func(context.Context, windowRef, screenPoint) error { return errCursor }); e != errCursor {
		t.Fatal("interruption", e)
	}
	if _, e := os.Stat(filepath.Join(dir, "result.txt")); !os.IsNotExist(e) {
		t.Fatal("interrupted press was sent", e)
	}
	aimed := false
	out, e := worker(func(_ context.Context, w windowRef, pt screenPoint) error {
		aimed = w.Handle == picked.Handle && w.PID == picked.PID && pt != (screenPoint{})
		if !aimed {
			return errCovered
		}
		return nil
	})
	if e != nil || !aimed {
		inspect()
		t.Fatal("aim", e, string(out))
	}
	_, verified, err := controlReceipt(strings.TrimSpace(string(out)))
	if err != nil || verified {
		inspect()
		t.Fatal("press", verified, err)
	}
	if got := waitFile("result.txt"); got != text {
		t.Errorf("app received %q", got)
	}
}
