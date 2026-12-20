package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (string, modelItem, string) {
	t.Helper()
	dir := t.TempDir()
	blob := []byte("local model payload")
	digest := sum(blob)
	payload := []byte(fmt.Sprintf(`{"config":{"digest":"sha256:%s","size":%d},"layers":[{"digest":"sha256:%s","size":%d}]}`, digest, len(blob), digest, len(blob)))
	item := modelItem{Name: "test:7b", Size: int64(len(blob)), Digest: sum(payload)}
	path := filepath.Join("blobs", "sha256-"+digest)
	for p, data := range map[string][]byte{path: blob, manifestPath("manifests", item.Name): payload} {
		dest := filepath.Join(dir, p)
		if e := os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(dest, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	return dir, item, path
}
func TestTransferSafety(t *testing.T) {
	src, m, blob := fixture(t)
	dst := t.TempDir()
	send := func(event) {}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if copyModel(ctx, src, dst, m, send) == nil {
		t.Fatal("cancelled copy")
	}
	if copyModel(context.Background(), src, src, m, send) == nil {
		t.Fatal("same folder")
	}
	if e := copyModel(context.Background(), src, dst, m, send); e != nil {
		t.Fatal(e)
	}
	if copyModel(context.Background(), src, dst, m, send) == nil {
		t.Fatal("overwrote a model")
	}
	if e := os.WriteFile(filepath.Join(src, blob), []byte("xxxxx model payload"), 0600); e != nil {
		t.Fatal(e)
	}
	bad := t.TempDir()
	if copyModel(context.Background(), src, bad, m, send) == nil {
		t.Fatal("corrupt layer accepted")
	}
	if _, e := os.Stat(filepath.Join(bad, manifestPath("manifests", m.Name))); !os.IsNotExist(e) {
		t.Fatal("incomplete model published")
	}
}
func TestMoveAndDelete(t *testing.T) {
	for _, scenario := range []string{"success", "missing", "changed", "full", "duplicate", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			src, m, _ := fixture(t)
			dst := t.TempDir()
			db, e := database(filepath.Join(t.TempDir(), "echo.db"))
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			s, e := setupStorage(db, src)
			if e != nil {
				t.Fatal(e)
			}
			if s.prefer("../") == nil || s.prefer("auto") != nil || s.preference() != "auto" {
				t.Fatal("preference")
			}
			s.launch = func(context.Context, string, bool) (endpoint, error) {
				return endpoint{address: "127.0.0.1:23456", folder: dst, close: func() {}}, nil
			}
			s.checkSpace = func(string, int64) error {
				if scenario == "full" {
					return io.ErrShortWrite
				}
				return nil
			}
			deleted := false
			checks := 0
			old := local
			defer func() { local = old }()
			local = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				entries := []modelItem{m}
				if r.URL.Host == "127.0.0.1:23456" {
					if _, e := os.Stat(filepath.Join(dst, manifestPath("manifests", m.Name))); (e != nil && scenario != "duplicate") || scenario == "missing" {
						entries = nil
					}
				} else if r.Method == "DELETE" {
					if r.URL.Path != "/api/delete" || checks < 2 {
						t.Fatal("premature removal")
					}
					deleted = true
				} else {
					checks++
					if scenario == "changed" && checks > 1 {
						entries[0].Digest = strings.Repeat("a", 64)
					}
				}
				data, _ := json.Marshal(map[string]any{"models": entries})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
			})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e = s.run(ctx, "move", task{conversation: conversation{Model: m.Name}, Target: "D:", Digest: m.Digest}, func(v event) {
				if scenario == "cancel" {
					cancel()
				}
			})
			if (e == nil) != (scenario == "success") || deleted != (scenario == "success") {
				t.Fatalf("deleted=%v err=%v", deleted, e)
			}
		})
	}
}
func TestStorageTask(t *testing.T) {
	var job task
	if json.Unmarshal([]byte(`{"Model":"gemma4:12b","Target":"E:","Store":"ollama"}`), &job) != nil || job.Model != "gemma4:12b" || job.Target != "E:" || catalogSize(job.Model) != 7700000000 {
		t.Fatal(job)
	}
}
