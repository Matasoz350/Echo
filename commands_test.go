package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExpandedDesktop(t *testing.T) {
	for query, want := range map[string]string{
		"Open Steam": "steam",
		"Open Steam and start the Counter-Strike game": "steam,cs2",
		"Launch CS2":                                           "cs2",
		"Open Visual Studio Code":                              "shortcut",
		"Please shut down my PC":                               "shutdown",
		"Can you turn my laptop off?":                          "shutdown",
		"Do not shut down my computer":                         "",
		"Explain how to shut down my PC":                       "",
		"If I ask you to shut down my computer, what happens?": "",
		"Can you write a story about shutdown?":                "",
	} {
		got, _ := desktopChoices(query)
		var ids []string
		for _, step := range got {
			ids = append(ids, step.ID)
		}
		if strings.Join(ids, ",") != want {
			t.Errorf("%q got %v", query, got)
		}
	}
}
func TestNotepadOutput(t *testing.T) {
	for _, p := range []string{"Write me some code in the note app", "Open Notepad and write a quote and save it on my desktop", "Write a quote and save it to my Desktop", "Can you write a Python program in Notepad?"} {
		if !wantsDraft(task{Agent: true, Prompt: p}) || wantsDraft(task{Prompt: p}) {
			t.Error(p)
		}
	}
	body := strings.Repeat(string(rune(96)), 3)
	d := draftStep("Write Python code in Notepad and save it on the Desktop", body+"python\nprint(123)\n"+body)
	if d.Draft != "print(123)" || !d.Desktop || !strings.HasSuffix(d.Name, ".txt") {
		t.Fatal(d)
	}
	path := t.TempDir()
	if err := createDocument(path, d.Name, d.Draft); err != nil {
		t.Fatal(err)
	}
	if err := createDocument(path, d.Name, "overwrite"); err == nil {
		t.Fatal("overwritten")
	}
}
func TestStartMenuLookup(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "Example.lnk")
	if err := os.WriteFile(p, []byte("mock"), 0600); err != nil {
		t.Fatal(err)
	}
	found, err := matchShortcut(context.Background(), []string{root}, "example")
	if err != nil || found != p {
		t.Fatal(found, err)
	}
	if _, err := matchShortcut(context.Background(), []string{root}, "Example --flags"); err == nil {
		t.Fatal("arguments allowed")
	}
}
