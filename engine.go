package main

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type message struct {
	Role    string       `json:"role"`
	Content string       `json:"content"`
	Sources []sourceLink `json:"sources,omitempty"`
}
type conversation struct {
	ID       string
	Model    string
	Messages []message
}
type event struct {
	Review      *screenReview `json:",omitempty"`
	Verified    bool
	Job, ChatID string
	Percent     *float64 `json:",omitempty"`
	Kind, Text  string
	Models      []string
	Items       []modelItem
	Sources     []sourceLink `json:",omitempty"`
	Facts       *factResult  `json:",omitempty"`
}

//go:embed catalog.json
var catalog string

// Only official Ollama library names. No custom hosts, paths or cloud tags.
var localTag = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*(\.[a-z0-9_-]+)*:[a-z0-9][a-z0-9_-]*(\.[a-z0-9_-]+)*$`)

func validDownload(tag string) bool {
	return len(tag) <= 160 && localTag.MatchString(tag) && !strings.Contains(tag, "cloud")
}

var local = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 5 * time.Minute}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func database(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS chats(id TEXT PRIMARY KEY, body TEXT NOT NULL, updated INTEGER); CREATE TABLE IF NOT EXISTS memories(note TEXT PRIMARY KEY)")
	if err == nil {
		err = initGraph(db)
	}
	if err == nil {
		err = migrateFacts(db)
	}
	return db, err
}
func save(db *sql.DB, c conversation) error {
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	_, e = db.Exec("INSERT OR REPLACE INTO chats VALUES(?,?,?)", c.ID, string(b), time.Now().UnixNano())
	return e
}
func history(db *sql.DB) ([]conversation, error) {
	rows, e := db.Query("SELECT body FROM chats ORDER BY updated DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []conversation{}
	for rows.Next() {
		var raw string
		var c conversation
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(raw), &c); e != nil {
			return nil, e
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
func request(ctx context.Context, path string, payload any) (io.ReadCloser, error) {
	method := "GET"
	var body io.Reader
	if payload != nil {
		method = "POST"
		b, e := json.Marshal(payload)
		if e != nil {
			return nil, e
		}
		body = bytes.NewReader(b)
	}
	if path == "delete" {
		method = http.MethodDelete
	}
	address, _ := ctx.Value(serverKey{}).(string)
	if address == "" {
		address = "127.0.0.1:11434"
	}
	req, e := http.NewRequestWithContext(ctx, method, "http://"+address+"/api/"+path, body)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	r, e := local.Do(req)
	if e != nil {
		return nil, errors.New("Cannot reach Ollama. Start Ollama and try again.")
	}
	if r.StatusCode != 200 {
		defer r.Body.Close()
		var v struct{ Error string }
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&v)
		return nil, fmt.Errorf("Ollama %s %s", r.Status, v.Error)
	}
	return r.Body, nil
}
func inventory(ctx context.Context) ([]modelItem, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, e := request(ctx, "tags", nil)
	if e != nil {
		return nil, e
	}
	defer b.Close()
	var v struct {
		Models []struct {
			Name, Digest string
			Size         int64
			Remote       string `json:"remote_model"`
			Host         string `json:"remote_host"`
		}
	}
	if e = json.NewDecoder(b).Decode(&v); e != nil {
		return nil, e
	}
	items := []modelItem{}
	for _, m := range v.Models {
		if m.Remote == "" && m.Host == "" && !strings.Contains(strings.ToLower(m.Name), "cloud") {
			items = append(items, modelItem{Name: m.Name, Digest: m.Digest, Size: m.Size})
		}
	}
	return items, nil
}
func installed(ctx context.Context) ([]string, error) {
	items, err := inventory(ctx)
	names := []string{}
	for _, item := range items {
		names = append(names, item.Name)
	}
	return names, err
}
func stream(r io.Reader, pull bool, send func(event)) error {
	thinking := false
	d := json.NewDecoder(r)
	for {
		var v struct {
			Error, Status    string
			Completed, Total int64
			Message          struct{ Content, Thinking string }
			Done             bool
		}
		if e := d.Decode(&v); e != nil {
			if e == io.EOF {
				return errors.New("Ollama disconnected before finishing.")
			}
			return e
		}
		if v.Error != "" {
			return errors.New(v.Error)
		}
		if pull {
			if v.Status == "success" {
				return nil
			}
			progress := event{Kind: "progress", Text: v.Status}
			if v.Total > 0 {
				pct := 100 * float64(min(v.Total, max(int64(0), v.Completed))) / float64(v.Total)
				progress.Text = fmt.Sprintf("Downloading %.1f%%", pct)
				progress.Percent = &pct
			}
			send(progress)
		} else {
			if v.Message.Thinking != "" && !thinking {
				thinking = true
				send(event{Kind: "phase", Text: "Thinking"})
			}
			if v.Message.Content != "" {
				send(event{Kind: "token", Text: v.Message.Content})
			}
			if v.Done {
				return nil
			}
		}
	}
}
func run(ctx context.Context, kind string, c conversation, send func(event)) error {
	return runTask(ctx, kind, task{conversation: c}, nil, send)
}
func runTask(ctx context.Context, kind string, t task, s *storage, send func(event)) error {
	c := t.conversation
	if kind == "scan" {
		names, e := installed(ctx)
		if e == nil {
			send(event{Kind: "models", Models: names})
		}
		return e
	}
	data := map[string]any{"model": c.Model, "stream": true}
	switch kind {
	case "pull":
		if !validDownload(c.Model) {
			return errors.New("Use a local Ollama tag such as qwen3:8b.")
		}
	case "chat":
		names, e := installed(ctx)
		if e != nil {
			return e
		}
		if !contains(names, c.Model) {
			return errors.New("Choose an installed local model.")
		}
		if len(c.Messages) == 0 {
			return errors.New("Enter a message.")
		}
		if t.Screen != nil {
			if s == nil {
				return errors.New("Screen view unavailable.")
			}
			return s.desktop.see(ctx, t, send)
		}
		if !t.Agent && classify(t.Prompt, t.Focus).Agent {
			send(event{Kind: "token", Text: "Agent Mode is off. Turn it on and ask again. No computer action was taken."})
			return nil
		}
		if s != nil && (t.Web || t.Agent || t.AutoRemember) {
			handled, err := s.assist(ctx, t, send)
			if handled || err != nil {
				return err
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Source buttons persist in Echo, separately from model-readable messages.
		messages := make([]message, len(c.Messages))
		for i, m := range c.Messages {
			messages[i] = message{Role: m.Role, Content: m.Content}
		}
		data["messages"] = messages
		if strings.HasPrefix(c.Model, "qwen3:") || strings.HasPrefix(c.Model, "gemma4:") {
			data["think"] = false
		}
		// Keep the loaded model available between turns, including on managed drives.
		data["keep_alive"] = "5m"
		data["options"] = chatOptions(c, runtime.NumCPU())
		if t.Spoken {
			data["keep_alive"] = "15m"
		}
		if s != nil && wantsDraft(t) {
			var draft strings.Builder
			err := chatResponse(ctx, data, func(e event) {
				if e.Kind == "token" && draft.Len() <= 1<<20 {
					draft.WriteString(e.Text)
				}
				send(e)
			}, 2*time.Minute)
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if strings.TrimSpace(draft.String()) == "" || draft.Len() > 1<<20 {
				return errors.New("No usable draft returned.")
			}
			return s.desktop.perform(ctx, []desktopStep{draftStep(t.Prompt, draft.String())}, send)
		}
		return chatResponse(ctx, data, send, 2*time.Minute)
	default:
		return errors.New("Unknown operation.")
	}
	body, e := request(ctx, kind, data)
	if e != nil {
		return e
	}
	defer body.Close()
	return stream(body, kind == "pull", send)
}
func contains(items []string, item string) bool {
	for _, s := range items {
		if s == item {
			return true
		}
	}
	return false
}

// Allow room for the Windows UI when model layers run on CPU.
func chatOptions(c conversation, cpus int) map[string]int {
	options := map[string]int{"num_thread": max(1, min(8, cpus/2))}
	if strings.HasPrefix(c.Model, "gemma4:") {
		n := 0
		for _, m := range c.Messages {
			n += len(m.Content)
		}
		// Use one size across greetings, memory, hardware and normal follow-ups.
		if n <= 6400 {
			options["num_ctx"] = 4096
		}
	}
	return options
}

// Bound the silent wait for the first visible token, not the full response.
func chatResponse(parent context.Context, data map[string]any, send func(event), wait time.Duration) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	timeout := errors.New("No reply arrived in time. Stop other GPU tasks or try a smaller model rated Good fit.")
	timer := time.AfterFunc(wait, func() { cancel(timeout) })
	defer timer.Stop()
	body, err := request(ctx, "chat", data)
	if err == nil {
		defer body.Close()
		batch := replyBatch{send: send, interval: 50 * time.Millisecond}
		err = stream(body, false, func(v event) {
			if v.Kind == "token" {
				timer.Stop()
			}
			batch.push(v)
		})
		batch.finish()
	}
	if context.Cause(ctx) == timeout {
		return timeout
	}
	return err
}
