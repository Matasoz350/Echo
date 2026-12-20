package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, e := database(path)
	if e != nil {
		t.Fatal(e)
	}
	c := conversation{"1", "gemma3:4b", []message{{Role: "user", Content: "Labas!"}}}
	if e = save(db, c); e != nil {
		t.Fatal(e)
	}
	c.Messages = append(c.Messages, message{Role: "assistant", Content: "Sveiki!"})
	if e = save(db, c); e != nil {
		t.Fatal(e)
	}
	db.Close()
	db, e = database(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	list, e := history(db)
	if e != nil || len(list) != 1 || len(list[0].Messages) != 2 || list[0].Messages[1].Content != "Sveiki!" {
		t.Fatal(e, list)
	}
}
func TestStream(t *testing.T) {
	for _, test := range []struct {
		input      string
		pull, fail bool
		want       string
	}{
		{`{"message":{"content":"hi"}}{"message":{"content":"!"},"done":true}`, false, false, "hi!"},
		{`{"status":"downloading","total":20,"completed":5}{"status":"success"}`, true, false, "Downloading 25.0%"},
		{`{"error":"disk full"}`, true, true, ""},
		{`{"message":{"content":"unfinished"}}`, false, true, "unfinished"},
	} {
		output := ""
		e := stream(strings.NewReader(test.input), test.pull, func(v event) { output += v.Text })
		if (e != nil) != test.fail || output != test.want {
			t.Fatal(e, output)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestLocalChat(t *testing.T) {
	old := local
	defer func() { local = old }()
	local = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "127.0.0.1:11434" {
			t.Fatal(r.URL)
		}
		data := `{"models":[{"name":"gemma3:4b"},{"name":"x:cloud"},{"name":"remote","remote_host":"example"}]}`
		if r.URL.Path == "/api/chat" {
			data = `{"message":{"content":"OK"},"done":true}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	for _, name := range []string{"remote", "x:cloud", "missing", "gemma3:4b"} {
		var got string
		e := run(context.Background(), "chat", conversation{"1", name, []message{{Role: "user", Content: "Test"}}}, func(v event) { got += v.Text })
		if name == "gemma3:4b" {
			if e != nil || got != "OK" {
				t.Fatal(e, got)
			}
		} else if e == nil {
			t.Fatal(name)
		}
	}
}

func TestCatalog(t *testing.T) {
	var data map[string]map[string]string
	if e := json.Unmarshal([]byte(catalog), &data); e != nil {
		t.Fatal(e)
	}
	if len(data) < 40 {
		t.Fatal("missing families")
	}
	for name, tags := range data {
		if len(tags) == 0 {
			t.Fatal(name)
		}
		for tag, size := range tags {
			if !validDownload(name+":"+tag) || size == "" {
				t.Fatal(name, tag, size)
			}
		}
	}
	for _, tag := range []string{"remote:cloud", "a:b-cloud", "a:../x", "host:123/path", "foo/bar:tag", "a:b@host", "a:b\n", "a:..", "x:"} {
		if validDownload(tag) {
			t.Fatal(tag)
		}
	}
}
