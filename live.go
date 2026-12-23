package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

func isMonitor(w windowRef) bool { return w.Handle == 0 && w.PID == 0 && w.App == "Main screen" }

// One current frame in RAM. Starting a new share invalidates all prior frames.
type liveDisplay struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	epoch   int
	frame   screenFrame
	updated time.Time
	capture func() (screenFrame, error)
	escape  func() bool
	notify  func(event)
	wg      sync.WaitGroup
}

func (d *liveDisplay) toggle(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.epoch++
	d.frame = screenFrame{}
	if !on {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	epoch := d.epoch
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer cancel()
		tick := time.NewTicker(60 * time.Millisecond)
		defer tick.Stop()
		var next time.Time
		for ctx.Err() == nil {
			stop := d.escape()
			if stop || !time.Now().Before(next) {
				var f screenFrame
				var err error
				if !stop {
					f, err = d.capture()
				}
				d.mu.Lock()
				if epoch != d.epoch {
					d.mu.Unlock()
					return
				}
				if stop || err != nil {
					d.cancel = nil
					d.frame = screenFrame{}
					message := "Main screen sharing stopped."
					if err != nil {
						message = "Couldn't read the main screen. Sharing stopped."
					}
					d.notify(event{Job: "display", Kind: "off", Text: message})
					d.mu.Unlock()
					return
				}
				d.frame = f
				d.updated = time.Now()
				if next.IsZero() {
					d.notify(event{Job: "display", Kind: "live"})
				}
				d.mu.Unlock()
				next = time.Now().Add(900 * time.Millisecond)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}
func (d *liveDisplay) close() { d.toggle(false); d.wg.Wait() }
func (d *liveDisplay) latest(ctx context.Context) (screenFrame, error) {
	for i := 0; i < 30; i++ {
		d.mu.Lock()
		active, f, stamp := d.cancel != nil, d.frame, d.updated
		d.mu.Unlock()
		if !active {
			break
		}
		if f.pixels != nil && time.Since(stamp) < 2200*time.Millisecond {
			return f, nil
		}
		select {
		case <-ctx.Done():
			return screenFrame{}, ctx.Err()
		case <-time.After(60 * time.Millisecond):
		}
	}
	return screenFrame{}, errors.New("No current frame. Start main screen sharing again.")
}

// Warm the local model as soon as Voice opens. Never send a transcript or
// start a second server just for preloading.
type preloader struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (p *preloader) start(s *storage, model, store string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	if model == "" || strings.Contains(strings.ToLower(model), "cloud") {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	p.cancel = cancel
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		defer cancel()
		if store != "" && store != "ollama" {
			s.endpointsMu.Lock()
			ep, ok := s.endpoints[store]
			s.endpointsMu.Unlock()
			if !ok || !ep.alive() {
				return
			}
			ctx = ep.context(ctx)
		}
		if checkLocalModel(ctx, model, false) != nil {
			return
		}
		r, err := request(ctx, "generate", map[string]any{"model": model, "prompt": "", "stream": false, "keep_alive": "15m", "options": chatOptions(conversation{Model: model}, 8)})
		if err == nil {
			r.Close()
		}
	}()
}
func (p *preloader) close() { p.start(nil, "", ""); p.wg.Wait() }
