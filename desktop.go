package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// These are the only objects understood by the Windows adapter. Never
// interpret model output as a process name, URL, file path or keystrokes.
type desktopStep struct {
	UI                   interaction
	ID, Label, URL       string
	Draft, Name, Profile string
	Desktop              bool
}
type desktopTools struct {
	website    func(context.Context, string) string
	driver     *driver
	screen     *screenTools
	files      func(context.Context, *desktopTools, shellRequest) (string, error)
	approveUI  func(context.Context, []desktopStep) error
	interact   func(context.Context, interaction) (string, bool, error)
	enabled    atomic.Bool
	execute    func(context.Context, desktopStep) error
	visible    func(context.Context, string) bool
	gameStatus func(context.Context, desktopStep) string
	escape     func() bool
	pause      time.Duration
}

type shortcut struct {
	desktopStep
	names *regexp.Regexp
}

func named(id, name, link, pattern string) shortcut {
	return shortcut{desktopStep{ID: id, Label: name, URL: link}, regexp.MustCompile("(?i)\\b(?:" + pattern + ")\\b")}
}

var shortcuts = []shortcut{
	named("steam", "Steam", "", "steam"),
	named("cs2", "Counter-Strike 2 via Steam", "", "counter[ -]?strike(?: 2)?|cs ?2"),
	named("notepad", "Notepad", "", "notepad|text editor|užrašinę"),
	named("calculator", "Calculator", "", "calculator|calc|skaičiuotuvą"),
	named("paint", "Paint", "", "paint|drawing app"),
	named("explorer", "File Explorer", "", "file explorer|windows explorer|file manager"),
	named("desktop", "Desktop folder", "", "desktop folder|darbalaukį"),
	named("documents", "Documents", "", "documents|dokumentus"),
	named("downloads", "Downloads", "", "downloads|atsisiuntimus"),
	named("workspace", "Echo workspace", "", "echo workspace|workspace folder"),
	named("browser", "Browser", "https://duckduckgo.com/", "browser|new tab|naršyklę"),
	named("twitch", "Twitch", "https://www.twitch.tv/", "twitch|twich|twtich"),
	named("youtube", "YouTube", "https://www.youtube.com/", "youtube"),
	named("wiki", "Wikipedia", "https://www.wikipedia.org/", "wikipedia"),
	named("github", "GitHub", "https://github.com/", "github"),
	named("google", "Google", "https://www.google.com/", "google"),
	named("maps", "Google Maps", "https://www.google.com/maps", "google maps"),
	named("ollama", "Ollama library", "https://ollama.com/library", "ollama library"),
}
var (
	desktopIntent   = regexp.MustCompile("(?i)^(?:(?:hey |hi )?echo[, ]+)?(?:(?:can|could|would|will) you |i want you to )?(?:please )?(?:open|launch|start|run|play|bring up|visit|go to|move|point|position|prepare|set up|create a new tab|atidaryk|paleisk|perkelk|paruošk)\\b")
	noDesktop       = regexp.MustCompile("(?i)\\b(?:do not|don['’]t|never|instead of|without|avoid|except|unless|if|no|not|neatidaryk|nepaleisk)\\b")
	webAddress      = regexp.MustCompile("(?i)(?:https://)?(?:[a-z0-9][a-z0-9-]*\\.)+[a-z]{2,}(?:/[a-z0-9/_~-]*)?")
	mouseRequest    = regexp.MustCompile("(?i)(?:move|point|position|perkelk) (?:the |my |your )?(?:mouse|pointer|cursor|pelę|žymeklį)")
	browserSearch   = regexp.MustCompile("(?i)\\b(?:search (?:for |the web for )?|look up )(.+)$")
	workspaceIntent = regexp.MustCompile("(?i)\\b(?:set up|prepare|start|paruošk)\\b.*\\b(?:study|work|writing|drawing|school|math|workspace|homework|session|mokslams)\\b")
)

// Only an explicit desktop request in this turn can grant capabilities.
// Bind destinations before invoking the model, never from retrieved text.
func desktopChoices(prompt string) ([]desktopStep, bool) {
	if powerRequest.MatchString(prompt) {
		return []desktopStep{{ID: "shutdown", Label: "Confirm Windows shutdown"}}, false
	}
	if !desktopIntent.MatchString(prompt) || noDesktop.MatchString(prompt) || len(prompt) > 800 {
		return nil, false
	}
	type hit struct {
		at   int
		step desktopStep
	}
	matches := []hit{}
	withBrowser := false
	if loc := browserSearch.FindStringSubmatchIndex(prompt); loc != nil && !sensitive(prompt) {
		q := strings.TrimSpace(prompt[loc[2]:loc[3]])
		matches = append(matches, hit{loc[0], desktopStep{ID: "search_tab", Label: "Browser search", URL: "https://duckduckgo.com/?kp=1&q=" + url.QueryEscape(q)}})
		prompt = prompt[:loc[0]]
		withBrowser = true
	}
	// Only bare public domains and explicitly typed HTTPS paths. No arbitrary
	// protocols, query strings, downloads, local files or model-chosen URLs.
	for _, loc := range webAddress.FindAllStringIndex(prompt, -1) {
		if loc[0] > 0 && !strings.ContainsRune(" \t\n,(", rune(prompt[loc[0]-1])) {
			continue
		}
		if loc[1] < len(prompt) && !strings.ContainsRune(" \t\n,)", rune(prompt[loc[1]])) && prompt[loc[1]:] != "." {
			continue
		}
		raw := prompt[loc[0]:loc[1]]
		if !strings.HasPrefix(raw, "https://") {
			raw = "https://" + raw
		}
		if !publicLink(raw) {
			continue
		}
		u, _ := url.Parse(raw)
		if !strings.Contains(u.Path, ".") && !strings.HasSuffix(u.Host, ".exe") {
			matches = append(matches, hit{loc[0], desktopStep{ID: "site", Label: u.Host, URL: raw}})
			withBrowser = true
		}
	}
	if loc := mouseRequest.FindStringIndex(prompt); loc != nil {
		tail := strings.ToLower(prompt[loc[1]:])
		pos := "center"
		for _, p := range []string{"top left", "top right", "bottom left", "bottom right", "left", "right", "top", "bottom"} {
			if strings.Contains(strings.ReplaceAll(tail, "-", " "), p) {
				pos = p
				break
			}
		}
		matches = append(matches, hit{loc[0], desktopStep{ID: "pointer_" + strings.ReplaceAll(pos, " ", "_"), Label: "Pointer to " + pos}})
		prompt = prompt[:loc[0]] + strings.Repeat(" ", loc[1]-loc[0]) + prompt[loc[1]:]
	}
	clean := webAddress.ReplaceAllStringFunc(prompt, func(s string) string { return strings.Repeat(" ", len(s)) })
	for _, s := range shortcuts {
		loc := s.names.FindStringIndex(clean)
		if loc == nil || s.ID == "google" && strings.Contains(strings.ToLower(clean), "google maps") {
			continue
		}
		if s.URL != "" && s.ID != "browser" {
			withBrowser = true
		}
		matches = append(matches, hit{loc[0], s.desktopStep})
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].at < matches[j].at })
	steps := []desktopStep{}
	seen := map[string]bool{}
	for _, h := range matches {
		if withBrowser && h.step.ID == "browser" {
			continue
		}
		k := h.step.ID + h.step.URL
		if seen[k] {
			continue
		}
		seen[k] = true
		steps = append(steps, h.step)
	}
	if len(steps) == 0 && workspaceIntent.MatchString(prompt) {
		// Let the model choose suitable offline apps for a general workspace.
		for _, s := range shortcuts {
			switch s.ID {
			case "notepad", "calculator", "paint", "documents", "workspace":
				steps = append(steps, s.desktopStep)
			}
		}
		return steps, true
	}
	if len(steps) == 0 {
		if m := programRequest.FindStringSubmatch(prompt); m != nil {
			name := strings.TrimSpace(m[1])
			steps = append(steps, desktopStep{ID: "shortcut", Label: "Start menu · " + name, Name: name})
		}
	}
	return steps, false
}

func (d *desktopTools) perform(ctx context.Context, steps []desktopStep, send func(event)) error {
	if len(steps) == 0 || len(steps) > maxActions {
		return errors.New("Ask for one to eight supported actions at a time.")
	}
	if d == nil || !d.enabled.Load() {
		return errors.New("Agent Mode is off.")
	}
	for _, step := range steps {
		if step.ID == "unsupported" {
			return fmt.Errorf("I couldn't plan %s. Nothing was run.", step.Label)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if d.escape != nil {
		go func() {
			ticker := time.NewTicker(30 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if d.escape() {
						cancel()
						return
					}
				}
			}
		}()
	}
	if hasStep(steps, "interact") {
		if d.interact == nil || d.approveUI == nil {
			return errors.New("App controls are unavailable.")
		}
		send(event{Kind: "phase", Text: "Agent · Review app controls"})
		if err := d.approveUI(ctx, steps); err != nil {
			return err
		}
	}
	for i, s := range steps {
		status := s.Label
		if s.ID == "account" {
			status = "Waiting for " + s.Name + " · Choose the profile in Steam if needed"
		}
		send(event{Kind: "phase", Text: fmt.Sprintf("Agent · %d/%d · %s · Esc to stop", i+1, len(steps), status)})
		select {
		case <-ctx.Done():
			return errors.New("Agent stopped.")
		case <-time.After(d.pause):
		}
		if !d.enabled.Load() || ctx.Err() != nil {
			return errors.New("Agent stopped.")
		}
		if s.ID == "interact" {
			result, verified, err := d.interact(ctx, s.UI)
			if ctx.Err() != nil {
				return errors.New("Agent stopped.")
			}
			if err != nil {
				return fmt.Errorf("%s · %w", s.Label, err)
			}
			send(event{Kind: "action", Text: s.Label + " · " + result, Verified: verified})
			continue
		}
		if err := d.execute(ctx, s); err != nil {
			if ctx.Err() != nil {
				return errors.New("Agent stopped.")
			}
			return errors.New("Could not complete " + s.Label + ". " + err.Error())
		}
		label := s.Label
		verified := s.ID == "account"
		if verified {
			label += " · active profile verified"
		}
		if s.URL != "" && d.website != nil {
			if browser := d.website(ctx, s.URL); browser != "" {
				verified = true
				label += " · site visible in " + browser
				send(event{Kind: "focus", Text: browser})
			} else if strings.HasSuffix(s.URL, "/") {
				label += " · I couldn't verify the active tab"
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
		if d.visible != nil && (s.ID == "notepad" || s.ID == "paint" || s.ID == "calculator" || s.ID == "steam" || s.ID == "shortcut" || s.ID == "music" && s.Name == "open") {
			name := s.ID
			if s.ID == "shortcut" {
				name = s.Name
			}
			if s.ID == "music" {
				name = "apple music"
			}
			if d.visible(ctx, name) {
				label += " · window visible"
				verified = true
			} else {
				if s.ID == "music" {
					return errors.New("I requested Apple Music, but no visible Apple Music window appeared within 12 seconds. Check Start or the taskbar.")
				}
				label += " · window not confirmed"
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
		if s.ID == "game" && d.gameStatus != nil {
			send(event{Kind: "phase", Text: "Agent · Checking Steam launch · Esc to stop"})
			status := d.gameStatus(ctx, s)
			verified = status == "Steam reports running"
			label += " · " + status
			if ctx.Err() != nil {
				return errors.New("Agent stopped.")
			}
		}
		if verified && (s.ID == "music" || s.ID == "shortcut" || s.ID == "notepad" || s.ID == "calculator" || s.ID == "paint" || s.ID == "steam") {
			app := s.ID
			if s.ID == "music" {
				app = "Apple Music"
			}
			if s.ID == "shortcut" {
				app = s.Name
			}
			send(event{Kind: "focus", Text: app})
		}
		send(event{Kind: "action", Text: label, Verified: verified})
	}
	return nil
}
