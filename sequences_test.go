package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSequences(t *testing.T) {
	for query, want := range map[string]string{
		"open Discord and then play music on Apple Music":                                 "shortcut:Discord,music:play",
		"open Steam then launch My Game then open Calculator":                             "steam:,game:My Game,calculator:",
		"open Apple Music and play some music":                                            "music:open,music:play",
		"play a specific title on Apple Music":                                            "unsupported:",
		"do not open steam and open Calculator":                                           "",
		"open steam select Example account and open rob run":                              "steam:,account:Example,game:rob run",
		"open steam and select account Example then launch My Game":                       "steam:,account:Example,game:My Game",
		"open steam and launch Counter-Strike 2":                                          "steam:,game:Counter-Strike 2",
		"can you open github and go to repositories and then go to sudoku duel":           "repo:",
		"open discord and then open calculator":                                           "shortcut:discord,calculator:",
		"play music on apple music":                                                       "music:play",
		"open Apple Music and play music":                                                 "music:open,music:play",
		"pause apple music":                                                               "music:pause",
		"open Steam and open Notepad":                                                     "steam:,notepad:",
		"open notepad then open github and go to repositories and then go to sudoku duel": "notepad:,repo:",
		"open github and go to repositories then open sudoku duel":                        "repo:",
		"open steam and select Example account and launch My Game then open Calculator":   "steam:,account:Example,game:My Game,calculator:",
		"open github and wikipedia in new tabs":                                           "github:,wiki:",
	} {
		steps, _ := sequence(query)
		var labels []string
		for _, s := range steps {
			if s.ID == "repo" && s.URL != "https://github.com/Matasoz350/Sudoku1v1" {
				t.Errorf("%s unexpected URL %s", query, s.URL)
			}
			labels = append(labels, s.ID+":"+s.Name)
		}
		if strings.Join(labels, ",") != want {
			t.Errorf("%s: got %v want %s", query, labels, want)
		}
	}
}
func TestDuplicateShortcuts(t *testing.T) {
	user, shared := t.TempDir(), t.TempDir()
	for _, root := range []string{user, shared} {
		if err := os.WriteFile(filepath.Join(root, "Discord.lnk"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, e := matchShortcut(context.Background(), []string{user, shared}, "discord")
	if e != nil || p != filepath.Join(user, "Discord.lnk") {
		t.Fatal(p, e)
	}
}
