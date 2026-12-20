package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestIndependentJobs(t *testing.T) {
	for _, cancelled := range []string{"chat", "pull"} {
		t.Run(cancelled, func(t *testing.T) {
			events := make(chan event, 8)
			finish := make(chan struct{})
			j := jobs{send: func(e event) { events <- e }, run: func(ctx context.Context, kind string, c task, send func(event)) error {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-finish:
					return nil
				}
			}}
			defer j.shutdown()
			if !j.start("chat", task{conversation: conversation{ID: "first"}}) || !j.start("pull", task{}) {
				t.Fatal("background tasks must overlap")
			}
			for _, other := range []string{"chat", "pull", "move", "remove"} {
				if j.start(other, task{}) {
					t.Fatal("conflicting action accepted", other)
				}
			}
			j.cancel(cancelled)
			select {
			case e := <-events:
				if e.Job != cancelled || e.Kind != "stopped" {
					t.Fatal(e)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("cancel timed out")
			}
			close(finish)
			select {
			case e := <-events:
				if e.Job == cancelled || e.Kind != "done" || e.Job == "chat" && e.ChatID != "first" {
					t.Fatal(e)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("second task did not finish")
			}
		})
	}
}
func TestDownloadBar(t *testing.T) {
	var got []event
	e := stream(strings.NewReader(`{"status":"pulling manifest"}{"total":1000,"completed":16}{"total":50,"completed":51}{"status":"success"}`), true, func(v event) { got = append(got, v) })
	if e != nil || len(got) != 3 || got[0].Percent != nil || *got[1].Percent != 1.6 || *got[2].Percent != 100 {
		t.Fatal(got, e)
	}
}
func TestGemmaChat(t *testing.T) {
	old := local
	defer func() { local = old }()
	local = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		data := `{"models":[{"name":"gemma4:26b"}]}`
		if r.URL.Path == "/api/chat" {
			var req struct {
				Think     *bool
				KeepAlive string `json:"keep_alive"`
				Options   map[string]int
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Think == nil || *req.Think || req.KeepAlive != "5m" || req.Options["num_ctx"] != 4096 {
				t.Fatal(req, err)
			}
			data = `{"message":{"thinking":"internal"}}{"message":{"content":"Hello!"},"done":true}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	var got []event
	err := run(context.Background(), "chat", conversation{"id", "gemma4:26b", []message{{Role: "user", Content: "Hello"}}}, func(e event) { got = append(got, e) })
	if err != nil || len(got) != 2 || got[0].Text != "Thinking" || got[1].Text != "Hello!" {
		t.Fatal(err, got)
	}
}
func TestSilentTimeout(t *testing.T) {
	old := local
	defer func() { local = old }()
	local = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	err := chatResponse(context.Background(), map[string]any{}, func(event) {}, 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "No reply") {
		t.Fatal(err)
	}
}

func TestResourceBudget(t *testing.T) {
	for _, size := range []int{20, 1501, 6000, 7000} {
		c := conversation{Model: "gemma4:26b", Messages: []message{{Role: "user", Content: strings.Repeat("a", size)}}}
		opt := chatOptions(c, 24)
		if opt["num_thread"] != 8 || chatOptions(c, 1)["num_thread"] != 1 {
			t.Fatal(opt)
		}
		if (opt["num_ctx"] == 4096) != (size <= 6400) {
			t.Fatal(opt)
		}
	}
}
