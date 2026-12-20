package main

import (
	"strings"
	"sync"
	"time"
)

// Send the first words immediately, then at most one text update per interval.
// A timer also drains short bursts when the model pauses mid-answer.
type replyBatch struct {
	mu       sync.Mutex
	send     func(event)
	pending  strings.Builder
	timer    *time.Timer
	interval time.Duration
}

func (b *replyBatch) flushLocked() {
	if b.pending.Len() > 0 {
		b.send(event{Kind: "token", Text: b.pending.String()})
		b.pending.Reset()
	}
}

func (b *replyBatch) tick() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.timer == nil {
		return
	}
	if b.pending.Len() == 0 {
		b.timer = nil
		return
	}
	b.flushLocked()
	b.timer.Reset(b.interval)
}

func (b *replyBatch) push(v event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if v.Kind != "token" {
		b.flushLocked()
		b.send(v)
		return
	}
	if b.timer == nil {
		b.send(v)
		b.timer = time.AfterFunc(b.interval, b.tick)
		return
	}
	b.pending.WriteString(v.Text)
}

// Called before the job emits done, stopped or failed.
func (b *replyBatch) finish() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.flushLocked()
}
