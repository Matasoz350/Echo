package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAppControls(t *testing.T) {
	for query, want := range map[string]string{
		"In Steam, click Library then type \"Rob Run\" into Search":         "Steam/click/Library/,Steam/type/Search/Rob Run",
		"Can you open Discord and search for project notes":                 "shortcut,Discord/type/Search/project notes",
		"click on the Library button in Steam":                              "Steam/click/Library/",
		"type hello into Search in Discord":                                 "Discord/type/Search/hello",
		"In Discord click the search bar and type \"alpha and click beta\"": "Discord/click/search/,Discord/type/search/alpha and click beta",
		"open Steam then press Library and click Friends":                   "steam,Steam/click/Library/,Steam/click/Friends/",
		"search Steam for Rob Run":                                          "Steam/type/Search/Rob Run",
		"In Example, fill Subject with test":                                "Example/type/Subject/test",
	} {
		steps, matched, err := interactionPlan(query)
		var got []string
		for _, s := range steps {
			if s.ID != "interact" {
				got = append(got, s.ID)
				continue
			}
			i := s.UI
			got = append(got, strings.Join([]string{i.App, i.Action, i.Target, i.Text}, "/"))
		}
		if err != nil || !matched || strings.Join(got, ",") != want {
			t.Errorf("%s -> %v %v", query, got, err)
		}
	}
	for _, p := range []string{"open Steam select Example account and launch My Game", "open YouTube and search for cats", "open browser and search for cats", "what can you click in Discord?", "open Steam and launch Rob Run"} {
		if _, matched, _ := interactionPlan(p); matched {
			t.Error("wrong route", p)
		}
	}
	for _, p := range []string{"in Discord type secret into Password", "In CMD click Run", "type hello", "In PowerShell.EXE, type abc into Search", "In Steam, click Library then type text", "in Discord click Send then type \"x into Search"} {
		if _, m, err := interactionPlan(p); !m || err == nil {
			t.Error("should fail closed", p)
		}
	}
}
func TestInteractionReceipts(t *testing.T) {
	turn := testTurn("In Steam, press Library then type Rob Run into Search")
	turn.Agent = true
	var events []event
	called := 0
	d := &desktopTools{approveUI: func(ctx context.Context, s []desktopStep) error { return nil },
		interact: func(ctx context.Context, i interaction) (string, bool, error) {
			called++
			if i.Action == "click" {
				return controlReceipt("invoked")
			}
			return controlReceipt("typed")
		}}
	d.enabled.Store(true)
	service := storage{desktop: d}
	send := func(e event) {
		if e.Kind == "action" {
			events = append(events, e)
		}
	}
	done, err := service.assist(context.Background(), turn, send)
	if !done || err != nil || len(events) != 2 || events[0].Verified || !events[1].Verified || called != 2 {
		t.Fatal(done, err, events)
	}
	d.approveUI = func(context.Context, []desktopStep) error { return errors.New("cancel") }
	if _, err = service.assist(context.Background(), turn, send); err == nil || called != 2 {
		t.Fatal("cancel failed")
	}
	if _, ok, e := controlReceipt(""); ok || e == nil {
		t.Fatal("empty result accepted")
	}
}
