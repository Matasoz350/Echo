package main

import (
	"context"
	"sync"
)

// Allow one generation alongside one download or inventory scan.
// Storage changes are exclusive because they may remove the active model.
type jobs struct {
	mu     sync.Mutex
	wg     sync.WaitGroup
	active map[string]context.CancelFunc
	run    func(context.Context, string, task, func(event)) error
	send   func(event)
	closed bool
}

func (j *jobs) start(kind string, t task) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return false
	}
	switch kind {
	case "chat", "pull", "scan", "remove", "move":
	default:
		return false
	}
	for other := range j.active {
		if !(kind == "chat" && (other == "pull" || other == "scan") || other == "chat" && (kind == "pull" || kind == "scan")) {
			return false
		}
	}
	if j.active == nil {
		j.active = make(map[string]context.CancelFunc)
	}
	ctx, cancel := context.WithCancel(context.Background())
	j.active[kind] = cancel
	j.wg.Add(1)
	go func() {
		defer j.wg.Done()
		deliver := func(v event) { v.Job = kind; v.ChatID = t.ID; j.send(v) }
		err := j.run(ctx, kind, t, deliver)
		result := event{Kind: "done"}
		if ctx.Err() != nil {
			result.Kind = "stopped"
		} else if err != nil {
			result.Kind = "failed"
			result.Text = err.Error()
		}
		cancel()
		j.mu.Lock()
		delete(j.active, kind)
		j.mu.Unlock()
		deliver(result)
	}()
	return true
}
func (j *jobs) cancel(kind string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if cancel := j.active[kind]; cancel != nil {
		cancel()
	}
}
func (j *jobs) shutdown() {
	j.mu.Lock()
	j.closed = true
	for _, cancel := range j.active {
		cancel()
	}
	j.mu.Unlock()
	j.wg.Wait()
}
