package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGameFallbacks(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"ROB RUN", "Robrun", "rob-run"} {
		id, err := resolveGame(ctx, nil, name)
		if err != nil || id != "4262460" {
			t.Fatal(name, id, err)
		}
	}
	root, other := t.TempDir(), t.TempDir()
	for _, r := range []string{root, other} {
		if err := os.MkdirAll(filepath.Join(r, "steamapps"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(dir, file, content string) {
		if err := os.WriteFile(filepath.Join(dir, "steamapps", file), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(root, "libraryfolders.vdf", `"path" "`+strings.ReplaceAll(other, `\`, `\\`)+`"`)
	write(other, "appmanifest_123.acf", `"name" "My Example-Game"`)
	id, err := resolveGame(ctx, []string{root}, "my example game")
	if id != "123" || err != nil {
		t.Fatal(id, err)
	}
	if _, err := resolveGame(ctx, []string{root}, "Example"); !errors.Is(err, errGameMissing) {
		t.Fatal(err)
	}
	write(root, "appmanifest_999.acf", `"name" "My Example-Game"`)
	if _, err := resolveGame(ctx, []string{root}, "my example game"); err == nil {
		t.Fatal("ambiguous game")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := resolveGame(cancelled, nil, "Robrun"); err == nil {
		t.Fatal("ignored stop")
	}
}
func TestDirectAgentRequests(t *testing.T) {
	for query, want := range map[string]string{
		"Play Rob Run":           "game",
		"Launch Robrun on Steam": "game",
		"Can you open Steam select Example account and open rob run":                                    "steam,account,game",
		"Open Steam and launch Rob Run then open Calculator":                                            "steam,game,calculator",
		"open Discord, Steam and Rob Run":                                                               "shortcut,steam,game",
		"open Discord and Calculator":                                                                   "shortcut,calculator",
		"open Steam and play My Game":                                                                   "steam,game",
		"open Calculator then open Steam and select my Example account and play Robrun then open Paint": "calculator,steam,account,game,paint",
		"open youtube and go to @Example":                                                               "site",
		"please open github and go to repositories then go to sudoku duel":                              "repo",
		"open Twitch and go to Example's channel then open Calculator":                                  "site,calculator",
	} {
		steps, _ := sequence(query)
		var ids []string
		for _, s := range steps {
			ids = append(ids, s.ID)
		}
		if strings.Join(ids, ",") != want || needsPlan(query, steps) {
			t.Errorf("%s -> %+v (want %s)", query, steps, want)
		}
	}
}
func TestLocalPlannerRecoversBeforeRunning(t *testing.T) {
	turn := testTurn("Fire up Discord and play Rob Run on Steam using the Example account")
	turn.Agent = true
	var ran []string
	d := &desktopTools{execute: func(ctx context.Context, s desktopStep) error {
		if s.ID == "game" && s.Profile != "Example" {
			t.Fatal("lost profile")
		}
		ran = append(ran, s.ID)
		return nil
	}}
	d.enabled.Store(true)
	attempts := 0
	mockHTTP(t, &local, func(req *http.Request) string {
		attempts++
		raw, _ := io.ReadAll(req.Body)
		if strings.Contains(string(raw), "private") || !strings.Contains(string(raw), turn.Prompt) || len(ran) > 0 {
			t.Fatal("planning context or early action")
		}
		answer := `{"steps":[{"action":"open","target":"Discord"},{"action":"account","target":"Example"},{"action":"game","target":"Rob Run"}]}`
		if attempts == 1 {
			answer = `{"steps":[{"action":"game","target":"Rob Run"}]}`
		}
		out, _ := json.Marshal(map[string]any{"message": message{Content: answer}})
		return string(out)
	})
	s := storage{desktop: d}
	handled, err := s.assist(context.Background(), turn, func(event) {})
	if !handled || err != nil || attempts != 2 || strings.Join(ran, ",") != "shortcut,steam,account,game" {
		t.Fatal(handled, err, attempts, ran)
	}
}
func TestPlannerRejectsInventedTargets(t *testing.T) {
	for _, p := range []proposal{{Action: "open", Target: "Calculator"}, {Action: "shutdown", Target: "Discord"}, {Action: "channel", Site: "youtube", Target: "Discord"}, {Action: "open", Target: "https://example.org"}, {Action: "game", Target: "Discord"}} {
		if _, err := compilePlan("Fire up Discord", []proposal{p}); err == nil {
			t.Error(p)
		}
	}
}
func TestIndependentWorkspace(t *testing.T) {
	for _, p := range []string{"Get me ready for math homework", "Set me up for a drawing session"} {
		steps, flex := sequence(p)
		if !flex || !hasStep(steps, "calculator") || !hasStep(steps, "paint") {
			t.Fatal(p, steps)
		}
	}
}

func TestSteamStatusReported(t *testing.T) {
	d := desktopTools{execute: func(context.Context, desktopStep) error { return nil }, gameStatus: func(context.Context, desktopStep) string { return "launch unconfirmed" }}
	d.enabled.Store(true)
	var last event
	err := d.perform(context.Background(), []desktopStep{gameStep("Example", "")}, func(e event) { last = e })
	if err != nil || last.Kind != "action" || !strings.Contains(last.Text, "unconfirmed") {
		t.Fatal(last, err)
	}
}
