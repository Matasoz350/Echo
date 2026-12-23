package main

import (
	"context"
	"errors"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"
)

// Parse only a bounded playback vocabulary. Keep games, videos, song titles
// and chained requests out of the transport controls.
var playbackWords = regexp.MustCompile(`(?i)^(play|unpause|resume|continue|put on|start|pause|stop|skip|next|previous|shuffle|pick|choose)(?: (?:me|some|something|any|a|an|the|my|some kind of|random|good|nice|interesting|new|different|another|next|previous|favorite|favourite|chill|cool|please|music|tunes|playlist|album|song|songs|track|tracks|it|apple music|on apple music|using apple music|in apple music|from apple music|again|now|back|currently playing|that|for me|listening to|where we left off))*$`)
var playerSuffix = regexp.MustCompile(`(?i)^(?:in |on )?apple music[, ]+(?:please )?`)

func playback(p, focus string) (string, bool) {
	p = strings.ToLower(p)
	if p == "start apple music" {
		return "", false
	}
	explicit := strings.Contains(p, "apple music")
	p = playerSuffix.ReplaceAllString(p, "")
	m := playbackWords.FindStringSubmatch(p)
	if m == nil {
		return "", false
	}
	related := explicit || mentioned(p, "music") || mentioned(p, "tunes") || mentioned(p, "song") || mentioned(p, "songs") || mentioned(p, "album") || mentioned(p, "playlist") || mentioned(p, "track") || mentioned(p, "tracks")
	if !related && appKey(focus) != "applemusic" && m[1] != "unpause" {
		return "", false
	}
	switch m[1] {
	case "pause", "stop":
		return "pause", true
	case "next", "previous", "skip":
		return m[1], true
	}
	if mentioned(p, "album") {
		return "album", true
	}
	if mentioned(p, "playlist") || m[1] == "shuffle" {
		return "playlist", true
	}
	if mentioned(p, "next") {
		return "next", true
	}
	if mentioned(p, "previous") {
		return "previous", true
	}
	return "play", true
}
func chooseCollection(g goal, view appView, history []string) (string, error) {
	collection := g.Media
	var tab, play string
	var choices []string
	for _, c := range view.Controls {
		label := strings.TrimSpace(c.Label)
		if label == "" || len(label) > 100 || sensitiveControl.MatchString(label) || riskyControl.MatchString(label) || sensitive(label) || contains(history, label) {
			continue
		}
		lower := strings.ToLower(label)
		if lower == collection+"s" || lower == "all "+collection+"s" {
			if !c.Selected {
				tab = label
			}
			continue
		}
		if lower == "play" || lower == "play all" || lower == "play "+collection {
			if play == "" || lower != "play" {
				play = label
			}
			continue
		}
		if c.Kind == collection && !c.Selected {
			choices = append(choices, label)
		}
	}
	if len(history) > 0 && history[len(history)-1] != "" && !strings.EqualFold(history[len(history)-1], collection+"s") && !strings.EqualFold(history[len(history)-1], "all "+collection+"s") {
		if play != "" {
			return play, nil
		}
		return "", errors.New("The collection opened, but I couldn't identify its Play button.")
	}
	if len(choices) > 0 {
		return choices[rand.IntN(len(choices))], nil
	}
	if tab != "" && len(history) == 0 {
		return tab, nil
	}
	return "", errors.New("Apple Music didn't expose a visible " + collection + " to choose.")
}

func (d *desktopTools) collection(ctx context.Context, t task, w windowRef, g goal, send func(event)) error {
	var history []string
	selected := ""
	pressedPlay := false
	for range 4 {
		if ctx.Err() != nil || !d.enabled.Load() {
			return errors.New("Agent stopped.")
		}
		if selected != "" && g.Media == "album" && d.driver.media(ctx, g.App, "check:"+g.Media+":"+selected) {
			send(event{Kind: "action", Verified: true, Text: "Apple Music · Playing " + selected})
			return nil
		}
		if pressedPlay {
			if d.driver.media(ctx, g.App, "status") {
				send(event{Kind: "action", Verified: true, Text: "Apple Music is playing. I couldn't confirm the " + g.Media + " title."})
				return nil
			}
			break
		}
		v, err := d.driver.observe(ctx, w, g)
		var label string
		if err == nil {
			label, err = chooseCollection(g, v, history)
		}
		if err != nil {
			if selected == "" {
				return d.offerView(ctx, t, w, g, err, send)
			}
			return err
		}
		if len(history) >= 3 {
			break
		}
		send(event{Kind: "phase", Text: "Agent · Apple Music · " + label})
		if err := d.driver.press(ctx, w, label, ""); err != nil {
			return err
		}
		pressedPlay = selected != ""
		history = append(history, label)
		if selected == "" && !strings.EqualFold(label, g.Media+"s") && !strings.EqualFold(label, "all "+g.Media+"s") {
			selected = label
		}
		send(event{Kind: "action", Text: "Apple Music · " + label})
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d.pause):
		}
	}
	return errors.New("I requested playback, but couldn't confirm the selected collection is playing.")
}

func routineMusicControl(label string) bool {
	switch strings.ToLower(label) {
	case "albums", "playlists", "all albums", "all playlists", "play", "pause", "play album", "play playlist", "play all", "shuffle":
		return true
	}
	return false
}
