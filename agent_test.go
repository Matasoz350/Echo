package main

import (
	"context"
	"testing"
)

func TestMusicRequests(t *testing.T) {
	for p, media := range map[string]string{
		"Play the music again.": "play", "Unpause": "play", "play it": "play", "Pause Apple Music": "pause",
		"Can you play some kind of album?": "album", "Open Apple Music and play a random album": "album",
		"play it again please": "play", "pick a playlist": "playlist", "play": "play", "start Apple Music": "",
	} {
		g, ok := parseGoal(p, "Apple Music")
		if !ok || g.Media != media || appKey(g.App) != "applemusic" || !classify(p, "Apple Music").Agent {
			t.Errorf("%q => %#v", p, g)
		}
	}
	for _, p := range []string{"play Rob Run", "play a video", "do not play the music", "pause music and open Discord"} {
		if _, ok := playback(p, "Apple Music"); ok {
			t.Errorf("transport swallowed %q", p)
		}
	}
}
func TestLaunchRouting(t *testing.T) {
	for _, p := range []string{"Open NordPass", "run the Nord Pass application", "open the app called NordPass"} {
		steps, _ := sequence(cleanCommand(p))
		if !classify(p, "").Agent || len(steps) != 1 || steps[0].ID != "shortcut" || appKey(steps[0].Name) != "nordpass" {
			t.Errorf("%q => %#v", p, steps)
		}
	}
	if !namedLink("Nord Pass.lnk", "NordPass") || namedLink("NordPass uninstall.lnk", "NordPass") || validApp("NordPass") {
		t.Fatal("launch-only matching")
	}
	if _, err := compilePlan("open PaintBox", []proposal{{Action: "game", Target: "PaintBox"}}); err == nil {
		t.Error("unrequested game")
	}
}
func TestResumeExistingPlayer(t *testing.T) {
	d := &desktopTools{driver: &driver{}}
	d.enabled.Store(true)
	d.driver.media = func(_ context.Context, app, action string) bool { return app == "Apple Music" && action == "play" }
	g, _ := parseGoal("Play the music", "Apple Music")
	var last event
	if err := d.drive(context.Background(), task{}, g, func(e event) { last = e }); err != nil || !last.Verified {
		t.Fatal(err, last)
	}
}
func TestCollectionPlayback(t *testing.T) {
	for _, kind := range []string{"album", "playlist"} {
		d := &desktopTools{driver: &driver{}}
		d.enabled.Store(true)
		steps := []string{kind + "s", "Playtime", "Play all"}
		presses := 0
		d.driver.observe = func(context.Context, windowRef, goal) (appView, error) {
			return appView{Controls: []controlView{{Label: steps[presses], Kind: kind}}}, nil
		}
		d.driver.press = func(_ context.Context, _ windowRef, label, contact string) error {
			if label != steps[presses] {
				t.Fatal(label)
			}
			presses++
			return nil
		}
		d.driver.media = func(_ context.Context, app, action string) bool {
			return presses == 3 && (action == "check:album:Playtime" || action == "status")
		}
		var last event
		err := d.collection(context.Background(), task{}, windowRef{}, goal{App: "Apple Music", Media: kind}, func(e event) { last = e })
		if err != nil || presses != 3 || !last.Verified {
			t.Fatal(err, last, presses)
		}
	}
}
