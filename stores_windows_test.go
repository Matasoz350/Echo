package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Simulate an Ollama process without downloading weights on CI.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "serve" && os.Getenv("ECHO_TEST_SERVER") == "1" {
		http.HandleFunc("/api/tags", func(w http.ResponseWriter, r *http.Request) {
			if os.Getenv("OLLAMA_MODELS") != os.Getenv("ECHO_EXPECTED_FOLDER") {
				http.Error(w, "folder mismatch", 500)
				return
			}
			fmt.Fprint(w, `{"models":[{"name":"test:7b","size":123}]}`)
		})
		http.ListenAndServe(os.Getenv("OLLAMA_HOST"), nil)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
func TestWindowsStoreServer(t *testing.T) {
	dir := t.TempDir()
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("ECHO_TEST_SERVER", "1")
	t.Setenv("ECHO_EXPECTED_FOLDER", dir)
	t.Setenv("OLLAMA_MODELS", "old path")
	t.Setenv("OLLAMA_HOST", "127.0.0.1:11434")
	ctx := context.Background()
	ep, e := startServer(ctx, exe, dir)
	if e != nil {
		t.Fatal(e)
	}
	m, e := lookup(ep.context(ctx), "test:7b")
	ep.close()
	if e != nil || m.Size != 123 {
		t.Fatal(m, e)
	}
	select {
	case <-ep.done:
	case <-time.After(5 * time.Second):
		t.Fatal("server left running")
	}
	drive := filepath.VolumeName(dir)
	if driveSpace(drive, 0) != nil || managedPath(drive) == "" || driveSpace("invalid", 0) == nil {
		t.Fatal("volume check")
	}
}
