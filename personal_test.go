package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func remember(db *sql.DB, s string) error { return changeNote(db, "", s) }
func TestMemories(t *testing.T) {
	p := filepath.Join(t.TempDir(), "echo.db")
	db, err := database(p)
	if err != nil {
		t.Fatal(err)
	}
	if remember(db, " ") == nil || remember(db, strings.Repeat("x", 601)) == nil {
		t.Fatal("invalid note")
	}
	for i := 0; i < 12; i++ {
		if err := remember(db, strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	if changeNote(db, "0", "1") == nil || changeNote(db, "missing", "test") == nil || changeNote(db, "0", "new") != nil {
		t.Fatal("edit conflict or replacement")
	}
	db.Close()
	db, err = database(p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	n, err := notes(db)
	if err != nil || len(n) != 12 || n[0] != "new" {
		t.Fatal(n, err)
	}
}
func TestCreateDocument(t *testing.T) {
	dir := t.TempDir()
	for _, s := range []string{"../bad.txt", "a:b.txt", "x.exe", "a.exe.txt", "a\\b.md", "x.txt\n"} {
		if createDocument(dir, s, "bad") == nil {
			t.Fatal(s)
		}
	}
	if err := createDocument(dir, "Žinutė.md", "hello"); err != nil {
		t.Fatal(err)
	}
	if createDocument(dir, "Žinutė.md", "overwrite") == nil {
		t.Fatal("overwrite")
	}
	b, err := os.ReadFile(filepath.Join(dir, "Žinutė.md"))
	if err != nil || string(b) != "hello" {
		t.Fatal(err)
	}
}

func TestMemoryBudget(t *testing.T) {
	db, err := database(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := 0; i < 6; i++ {
		if err := remember(db, strings.Repeat(strconv.Itoa(i), 600)); err != nil {
			t.Fatal(err)
		}
	}
	if remember(db, "overflow") == nil {
		t.Fatal("overflow")
	}
	if changeNote(db, strings.Repeat("0", 600), "short") != nil || remember(db, "more") != nil {
		t.Fatal("reuse space")
	}
}
func TestGraph(t *testing.T) {
	db, err := database(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := remember(db, "one"); err != nil {
		t.Fatal(err)
	}
	if err := saveNode(db, "", "two", "Ideas", []int{1}); err != nil {
		t.Fatal(err)
	}
	if err := saveNode(db, "two", "one", "Home", nil); err == nil {
		t.Fatal("duplicate")
	}
	if err := saveNode(db, "one", "three", "Work", []int{2}); err != nil {
		t.Fatal(err)
	}
	g, err := graph(db)
	if err != nil || len(g.Links) != 1 || g.Nodes[0].Note != "three" || g.Nodes[1].Category != "Ideas" {
		t.Fatal(g, err)
	}
	if _, err := db.Exec("DELETE FROM memories WHERE note='three'"); err != nil {
		t.Fatal(err)
	}
	g, err = graph(db)
	if err != nil || len(g.Nodes) != 1 || len(g.Links) != 0 {
		t.Fatal(g, err)
	}
}

func TestProfileVisibleAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := database(path)
	if err != nil {
		t.Fatal(err)
	}
	profile := "Every time we chat call me River. " + strings.Repeat("I enjoy art. ", 24) + "My main language is Italian."
	if _, err = saveFacts(db, profile); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = database(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	g, err := graph(db)
	if err != nil || len(g.Nodes) != 3 || g.Nodes[0].Note != "Call me River" {
		t.Fatal(g, err)
	}
	n, err := notes(db)
	if err != nil || len(n) != 3 || n[1] != "I enjoy art" {
		t.Fatal(n, err)
	}
}
