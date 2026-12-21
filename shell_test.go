package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackagedApps(t *testing.T) {
	apps := []installedApp{{"Apple Music", "Fake.App_123!App"}, {"Apple Music", "AppleInc.AppleMusicWin_nzyj5cx40ttqa!App"}, {"Music Maker", "Maker.Editor_ab123!App"}}
	if id, err := packagedApp(apps, "Apple Music"); err != nil || id != apps[1].AppID {
		t.Fatal(id, err)
	}
	if id, err := packagedApp(apps, "music maker"); err != nil || id != apps[2].AppID {
		t.Fatal(id, err)
	}
	for _, bad := range []string{"AppleInc.AppleMusic_123!App /anything", "AppleInc.AppleMusic_123!App;foo", "Other.App_123!App"} {
		if _, err := packagedApp([]installedApp{{"Apple Music", bad}}, "Apple Music"); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := packagedApp(append(apps, installedApp{"Music Maker", "Other_122!App"}), "music maker"); err == nil {
		t.Fatal("ambiguous app")
	}
}
func TestMusicVisibility(t *testing.T) {
	for _, visible := range []bool{false, true} {
		request := "Can you open Apple Music?"
		if !desktopRequest(request) || desktopRequest("How do I open Apple Music?") {
			t.Fatal("Agent off guard")
		}
		steps, _ := sequence(request)
		if len(steps) != 1 || steps[0].ID != "music" || steps[0].Name != "open" {
			t.Fatal(steps)
		}
		count := 0
		d := &desktopTools{execute: func(context.Context, desktopStep) error { count++; return nil }, visible: func(_ context.Context, name string) bool { return visible && name == "apple music" }}
		d.enabled.Store(true)
		var verified bool
		err := d.perform(context.Background(), append(steps, desktopStep{ID: "music", Name: "play"}), func(e event) { verified = verified || e.Verified })
		if visible != verified || visible != (err == nil) || !visible && count != 1 {
			t.Fatal(err, verified, count)
		}
	}
}
func TestFileTools(t *testing.T) {
	for _, p := range []string{"Show my installed apps", "list files in my downloads", "Find notes in Documents.", "Read D:\\Notes\\essay.txt", "Open folder C:\\Files", "summarize notes.txt in documents"} {
		if _, ok := parseShell(p); !ok {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"show me a recipe", "do not read Documents", "read \\\\server\\dir", "run cmd.exe"} {
		if _, ok := parseShell(p); ok {
			t.Fatal(p)
		}
	}
	base, err := os.MkdirTemp(".", "echofiles-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	root, _ := filepath.Abs(base)
	path := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(path, []byte("a simple example"), 0600); err != nil {
		t.Fatal(err)
	}
	allow := func(string) error { return nil }
	reject := func(string) error { return errors.New("cancel") }
	ctx := context.Background()
	if _, err := fileResult(ctx, shellRequest{op: "read"}, path, reject, nil); err == nil {
		t.Fatal("unreviewed")
	}
	if v, err := fileResult(ctx, shellRequest{op: "read"}, path, allow, nil); err != nil || v != "a simple example" {
		t.Fatal(v, err)
	}
	if v, err := fileResult(ctx, shellRequest{op: "find", filter: "not"}, root, allow, nil); err != nil || !strings.Contains(v, "notes.txt") {
		t.Fatal(v, err)
	}
	for _, bad := range []string{"passwords.txt", ".env", "program.exe"} {
		other := filepath.Join(root, bad)
		if err := os.WriteFile(other, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := fileResult(ctx, shellRequest{op: "read"}, other, allow, nil); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestFileRequestsStayLocal(t *testing.T) {
	turn := testTurn("summarize notes.txt in Documents")
	turn.Agent = true
	turn.Web = true
	turn.AutoRemember = true
	calls := 0
	d := &desktopTools{files: func(context.Context, *desktopTools, shellRequest) (string, error) {
		calls++
		return "example content", nil
	}}
	s := &storage{desktop: d}
	if _, err := s.assist(context.Background(), turn, func(event) {}); err == nil || calls != 0 {
		t.Fatal("agent off")
	}
	d.enabled.Store(true)
	done, err := s.assist(context.Background(), turn, func(event) {})
	if err != nil || done || calls != 1 || !strings.Contains(turn.Messages[len(turn.Messages)-1].Content, "example content") {
		t.Fatal(done, err, calls)
	}
}
