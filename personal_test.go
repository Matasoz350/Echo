package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMemories(t *testing.T) {
	p := filepath.Join(t.TempDir(), "echo.db")
	db, err := database(p)
	if err != nil {
		t.Fatal(err)
	}
	if remember(db, " ") == nil || remember(db, strings.Repeat("x", 241)) == nil {
		t.Fatal("invalid note")
	}
	for i := 0; i < 12; i++ {
		if err := remember(db, strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	if remember(db, "overflow") == nil {
		t.Fatal("limit")
	}
	db.Close()
	db, err = database(p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	n, err := notes(db)
	if err != nil || len(n) != 12 || n[0] != "0" {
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
