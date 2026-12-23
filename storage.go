package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type serverKey struct{}
type modelItem struct {
	Name, Digest, Store string
	Size                int64
}
type task struct {
	Focus  string
	Screen *windowRef
	Cloud  bool
	Spoken bool
	City   string
	conversation
	Store, Target, Digest    string
	Prompt                   string
	Web, Agent, AutoRemember bool
}
type endpoint struct {
	address, folder string
	done            <-chan struct{}
	close           func()
}

func (e endpoint) context(ctx context.Context) context.Context {
	return context.WithValue(ctx, serverKey{}, e.address)
}
func (e endpoint) alive() bool {
	select {
	case <-e.done:
		return false
	default:
		return true
	}
}

type storage struct {
	desktop     *desktopTools
	endpointsMu sync.Mutex
	db          *sql.DB
	endpoints   map[string]endpoint
	launch      func(context.Context, string, bool) (endpoint, error)
	checkSpace  func(string, int64) error
}

var drivePattern = regexp.MustCompile(`^[A-Z]:$`)
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func setupStorage(db *sql.DB, folder string) (*storage, error) {
	_, err := db.Exec("CREATE TABLE IF NOT EXISTS storage (key TEXT PRIMARY KEY, value TEXT NOT NULL)")
	return &storage{db: db, endpoints: map[string]endpoint{"ollama": {address: "127.0.0.1:11434", folder: folder}}}, err
}
func (s *storage) preference() string {
	var v string
	s.db.QueryRow("SELECT value FROM storage WHERE key='preferred'").Scan(&v)
	if drivePattern.MatchString(v) || v == "auto" {
		return v
	}
	return "ollama"
}
func (s *storage) prefer(v string) error {
	if !drivePattern.MatchString(v) && v != "auto" && v != "ollama" {
		return errors.New("Choose a drive from the list.")
	}
	_, e := s.db.Exec("INSERT OR REPLACE INTO storage VALUES('preferred',?)", v)
	return e
}
func (s *storage) open(ctx context.Context, key string, create bool) (endpoint, error) {
	s.endpointsMu.Lock()
	defer s.endpointsMu.Unlock()
	if ep, ok := s.endpoints[key]; ok {
		if ep.alive() {
			return ep, nil
		}
		ep.close()
		delete(s.endpoints, key)
	}
	if !drivePattern.MatchString(key) {
		return endpoint{}, errors.New("Invalid model drive.")
	}
	if !create {
		var saved string
		if s.db.QueryRow("SELECT value FROM storage WHERE key=?", key).Scan(&saved) != nil {
			return endpoint{}, errors.New("Unknown storage location.")
		}
	}
	ep, e := s.launch(ctx, key, create)
	if e != nil {
		return endpoint{}, e
	}
	if create {
		if _, e = s.db.Exec("INSERT OR REPLACE INTO storage VALUES(?,?)", key, ep.folder); e != nil {
			ep.close()
			return endpoint{}, e
		}
	}
	s.endpoints[key] = ep
	return ep, nil
}
func (s *storage) close() {
	for _, ep := range s.endpoints {
		if ep.close != nil {
			ep.close()
		}
	}
}
func (s *storage) scan(ctx context.Context, send func(event)) error {
	rows, e := s.db.Query("SELECT key FROM storage WHERE key GLOB '[A-Z]:' ORDER BY key")
	if e != nil {
		return e
	}
	keys := []string{"ollama"}
	for rows.Next() {
		var key string
		if e = rows.Scan(&key); e != nil {
			rows.Close()
			return e
		}
		keys = append(keys, key)
	}
	rows.Close()
	seen := map[string]bool{}
	names := []string{}
	items := []modelItem{}
	warnings := []string{}
	online := false
	for _, key := range keys {
		ep, err := s.open(ctx, key, false)
		var list []modelItem
		if err == nil {
			list, err = inventory(ep.context(ctx))
		}
		if err != nil {
			warnings = append(warnings, key+" — "+err.Error())
			continue
		}
		online = true
		for _, m := range list {
			m.Store = key
			items = append(items, m)
			if !seen[m.Name] {
				names = append(names, m.Name)
				seen[m.Name] = true
			}
		}
	}
	if !online {
		return errors.New(strings.Join(warnings, " "))
	}
	sort.Strings(names)
	send(event{Kind: "models", Models: names, Items: items, Text: strings.Join(warnings, " ")})
	return nil
}
func lookup(ctx context.Context, name string) (modelItem, error) {
	list, err := inventory(ctx)
	if err != nil {
		return modelItem{}, err
	}
	for _, m := range list {
		if m.Name == name {
			return m, nil
		}
	}
	return modelItem{}, nil
}
func checkItem(ctx context.Context, name, digest string) (modelItem, error) {
	item, err := lookup(ctx, name)
	if err != nil {
		return item, err
	}
	if !digestPattern.MatchString(strings.TrimPrefix(digest, "sha256:")) || item.Name == "" || item.Digest != digest {
		return item, errors.New("Model changed or missing. Refresh Storage and try again.")
	}
	return item, nil
}
func removeModel(ctx context.Context, name, digest string) error {
	if _, err := checkItem(ctx, name, digest); err != nil {
		return err
	}
	b, e := request(ctx, "delete", map[string]string{"model": name})
	if e != nil {
		return e
	}
	b.Close()
	return nil
}
func (s *storage) run(ctx context.Context, kind string, t task, send func(event)) error {
	if kind == "chat" && t.Cloud {
		return cloudQuestion(ctx, t, send)
	}
	if kind == "scan" {
		return s.scan(ctx, send)
	}
	if t.Store == "" {
		t.Store = "ollama"
	}
	if kind == "pull" {
		if !validDownload(t.Model) {
			return errors.New("Invalid model tag.")
		}
		if t.Store != "ollama" {
			if err := s.checkSpace(t.Store, catalogSize(t.Model)); err != nil {
				return err
			}
		}
	}
	src, err := s.open(ctx, t.Store, kind == "pull")
	if err != nil {
		return err
	}
	source := src.context(ctx)
	switch kind {
	case "pull", "chat":
		return runTask(source, kind, t, s, send)
	case "remove":
		return removeModel(source, t.Model, t.Digest)
	case "move":
		item, err := checkItem(source, t.Model, t.Digest)
		if err != nil {
			return err
		}
		if t.Target == t.Store || !drivePattern.MatchString(t.Target) {
			return errors.New("Choose another drive.")
		}
		if err = s.checkSpace(t.Target, item.Size); err != nil {
			return err
		}
		dst, err := s.open(ctx, t.Target, true)
		if err != nil {
			return err
		}
		target := dst.context(ctx)
		existing, err := lookup(target, item.Name)
		if err != nil {
			return err
		}
		if existing.Name != "" {
			return errors.New("The destination already has this model. Neither copy was changed.")
		}
		send(event{Kind: "progress", Text: "Checking model files…"})
		folder := sourceFolder(source, src.folder, item)
		if err = copyModel(ctx, folder, dst.folder, item, send); err != nil {
			return fmt.Errorf("Original kept. %w", err)
		}
		send(event{Kind: "progress", Text: "Verifying destination…"})
		copied, err := checkItem(target, item.Name, item.Digest)
		if err != nil || copied.Size != item.Size {
			return errors.New("Destination could not be verified. Original kept.")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// From here cleanup must finish even when the user closes the progress panel.
		cleanup, cancel := context.WithTimeout(src.context(context.Background()), 30*time.Second)
		defer cancel()
		if err = removeModel(cleanup, item.Name, item.Digest); err != nil {
			return fmt.Errorf("Destination verified. Check the original before retrying. %w", err)
		}
		return nil
	}
	return errors.New("Unknown action.")
}

func (s *storage) lastModel() string {
	var tag string
	s.db.QueryRow("SELECT value FROM storage WHERE key='lastModel'").Scan(&tag)
	return tag
}

func (s *storage) rememberModel(tag string) error {
	if tag == "" || len(tag) > 512 || strings.ContainsAny(tag, "\x00\n\r") {
		return errors.New("Invalid model name.")
	}
	_, err := s.db.Exec("INSERT OR REPLACE INTO storage VALUES('lastModel',?)", tag)
	return err
}
