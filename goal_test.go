package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAgentIntent(t *testing.T) {
	for _, s := range []string{"Can you open Brave and then YouTube?", "Play me some kind of music", "Open Apple Music", "In Notepad, click File", "Show installed apps", "Call Alice on Discord", "Please open Spotify", "Turn off my computer", "Open Discord and start a call with Alex"} {
		if !classify(s, "").Agent {
			t.Errorf("Missed %q", s)
		}
	}
	for _, s := range []string{"How do I open Apple Music?", "Don't open Brave", "Hello", "What is a browser?", "Can you explain a song?"} {
		if classify(s, "").Agent {
			t.Errorf("Unexpected tool %q", s)
		}
	}
	for _, s := range []string{"What is on my screen?", "Can you see my main monitor?", "Share my screen", "Tell me what you see on my display"} {
		if !classify(s, "").Screen {
			t.Errorf("Missed screen %q", s)
		}
	}
}
func TestFollowUps(t *testing.T) {
	for _, v := range [][5]string{
		{"Open Brave and then YouTube", "", "brave", "www.youtube.com", ""},
		{"Hey Echo, can you please open Brave and go to YouTube and play some interesting video?", "", "brave", "www.youtube.com", "video"},
		{"Open YouTube in Brave", "", "brave", "www.youtube.com", ""},
		{"Go to Wikipedia", "chrome", "chrome", "wikipedia.org", ""},
		{"Open Apple Music.", "", "Apple Music", "", ""},
		{"Just play me some kind of music.", "Apple Music", "Apple Music", "", "play"},
		{"Open Apple Music and play a playlist", "", "Apple Music", "", "playlist"},
		{"Open discord and start a call with Alice", "", "discord", "", ""},
		{"Open Brave, then go to youtube", "", "brave", "youtube.com", ""},
		{"In Photos, go to Favorites", "", "Photos", "", ""},
	} {
		g, ok := parseGoal(v[0], v[1])
		if !ok || g.App != v[2] || !strings.Contains(g.URL, v[3]) || g.Media != v[4] {
			t.Errorf("%s => %#v", v[0], g)
		}
	}
	if g, _ := parseGoal("Call Alice on Discord", ""); g.Contact != "Alice" {
		t.Error(g)
	}
	if resolveAppName([]installedApp{{Name: "Example Studio"}, {Name: "Example Browser"}}, "Example") != "Example" {
		t.Error("ambiguous app")
	}
}
func TestDriveEvidence(t *testing.T) {
	d := &desktopTools{driver: &driver{}}
	d.enabled.Store(true)
	a := d.driver
	a.launch = func(context.Context, goal) (windowRef, error) { return windowRef{App: "brave"}, nil }
	a.observe = func(context.Context, windowRef, goal) (appView, error) { return appView{Host: "unrelated.com"}, nil }
	g, _ := parseGoal("open brave then youtube", "")
	var actions []event
	send := func(e event) {
		if e.Kind == "action" {
			actions = append(actions, e)
		}
	}
	run := func() error { return d.drive(context.Background(), task{}, g, send) }
	if err := run(); err == nil || len(actions) != 1 {
		t.Fatal(err, actions)
	}
	a.observe = func(context.Context, windowRef, goal) (appView, error) { return appView{Host: "youtube.com"}, nil }
	if err := run(); err != nil || len(actions) != 3 || !actions[2].Verified {
		t.Fatal(err, actions)
	}
	g, _ = parseGoal("Open Discord and call my friends", "")
	if err := run(); err == nil || !strings.Contains(err.Error(), "specific") {
		t.Fatal(err)
	}
	g, _ = parseGoal("play some music", "Apple Music")
	plays := 0
	a.media = func(_ context.Context, app, action string) bool { plays++; return action == "status" && plays == 2 }
	a.observe = func(context.Context, windowRef, goal) (appView, error) {
		return appView{Controls: []controlView{{Label: "Play"}}}, nil
	}
	a.press = func(_ context.Context, w windowRef, label, contact string) error {
		if label != "Play" {
			t.Fatal(label)
		}
		return nil
	}
	if err := run(); err != nil || plays != 2 || !actions[len(actions)-1].Verified {
		t.Fatal(err, actions)
	}
	a.launch = func(context.Context, goal) (windowRef, error) { return windowRef{}, errors.New("missing") }
	if run() == nil {
		t.Fatal("false launch success")
	}
}
func TestLiveRevocation(t *testing.T) {
	live := &liveDisplay{capture: func() (screenFrame, error) { return testFrame(99), nil }, notify: func(event) {}, escape: func() bool { return false }}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	live.toggle(true)
	if f, e := live.latest(ctx); e != nil || f.pixels == nil {
		t.Fatal(e)
	}
	live.close()
	if _, e := live.latest(ctx); e == nil {
		t.Fatal("stale frame")
	}
}
