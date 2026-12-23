package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Intent detection and execution use the same normalized user utterance.
// The focused app comes only from a prior observed window in this chat.
type goal struct{ App, URL, Task, Media, Contact string }
type toolRequest struct{ Agent, Screen bool }

var (
	askScreen   = regexp.MustCompile(`(?i)\b(?:my|the|this|main|current|primary|your) (?:main |primary |computer )?(?:screen|monitor|display)\b|^(?:what (?:do|can) you see|what am i looking at|share screen|screen share)$`)
	viewVerb    = regexp.MustCompile(`(?i)\b(?:see|showing|displayed|look|watch|view|what|read|describe|share|check|explain|tell|recognize|on|identify|analyze|analyse)\b`)
	lead        = regexp.MustCompile(`(?i)^(?:(?:hey|hi|okay|ok)[ ,]+)?(?:echo[, ]+)?(?:(?:can|could|would|will) you |(?:i want|i need|i'd like) you to )?(?:please |just |now |then |go ahead and )*`)
	openVerb    = regexp.MustCompile(`(?i)^(?:open(?: up)?|launch|start|bring up|pull up|fire up|switch to|load|run|go to|visit) (?:the |my )?`)
	goalJoin    = regexp.MustCompile(`(?i)(?:,\s*|\s+(?:and then|and|then|after that)\s+)(?:and |then )*(?:please )?`)
	browserName = regexp.MustCompile(`(?i)^(brave|google chrome|chrome|microsoft edge|edge|mozilla firefox|firefox)(?: browser)?$`)
	browserEnd  = regexp.MustCompile(`(?i) (?:in|on|using|with) (?:the |my )?(brave|google chrome|chrome|microsoft edge|edge|mozilla firefox|firefox)(?: browser)?$`)
	musicAsk    = regexp.MustCompile(`(?i)^(?:play|put on|resume|start|pause|stop|skip|next|previous|shuffle)(?: me)?(?: (?:some|something|any|a|an|the|my|some kind of|random|good|nice|interesting|new|somewhere|different|another|next|previous|favorite|favourite|chill|cool|please|music|tunes|playlist|song|songs|track|tracks|it|apple music|on apple music|in apple music|from apple music))+$`)
	playVideo   = regexp.MustCompile(`(?i)^(?:play|watch|put on|pick|choose|start)\b`)
	callCommand = regexp.MustCompile(`(?i)^(?:call|(?:make|place|start|begin) (?:a |an )?(?:voice |audio )?call (?:to|with)) (.+?)(?: (?:on|in|using) discord)?$`)
	appVerb     = regexp.MustCompile(`(?i)^(?:click|press|tap|type|enter|fill|select|choose|navigate|go to|find|search for|switch to|show|open|play|pause|resume|shuffle|skip|call|start a call|start a voice call|turn on|turn off|enable|disable)\b`)
	inAppGoal   = regexp.MustCompile(`(?i)^(?:in|inside|on) ([\pL\pN ._-]{1,48}?)[, ]+((?:go to|play|choose|open|navigate to|switch to|call|start a call|turn on|turn off|enable|disable|show) .+)$`)
)

func cleanCommand(p string) string {
	p = strings.TrimRight(strings.Join(strings.Fields(p), " "), ".!? ")
	p = lead.ReplaceAllString(p, "")
	p = regexp.MustCompile(`(?i)[, ]+please$`).ReplaceAllString(p, "")
	p = regexp.MustCompile(`(?i)\byou tube\b`).ReplaceAllString(p, "YouTube")
	p = regexp.MustCompile(`(?i)\bnord[ -]?pass\b`).ReplaceAllString(p, "NordPass")
	if openVerb.MatchString(p) {
		p = regexp.MustCompile(`(?i)[, ]+(?:(?:the|my) )?(?:desktop |windows )?(?:app|application|program)(?: for me)?$`).ReplaceAllString(p, "")
		p = regexp.MustCompile(`(?i)^(?:open|run|launch|start) (?:the |my )?(?:app|application|program) (?:called )?`).ReplaceAllString(p, "open ")
	}
	return p
}
func browserKey(name string) string {
	m := browserName.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	parts := strings.Fields(strings.ToLower(m[1]))
	return parts[len(parts)-1]
}
func browserGoal(browser, tail string) (goal, bool) {
	key := browserKey(browser)
	if key == "" {
		return goal{}, false
	}
	g := goal{App: key}
	if tail == "" {
		return g, true
	}
	parts := goalJoin.Split(tail, 2)
	dest := openVerb.ReplaceAllString(parts[0], "")
	host := siteHost(dest)
	if host != "" {
		g.URL = "https://" + host + "/"
	} else if steps := navigation("open " + dest); len(steps) == 1 && steps[0].URL != "" {
		g.URL = steps[0].URL
	} else if strings.HasPrefix(dest, "https://") && publicLink(dest) {
		g.URL = dest
	} else {
		return goal{}, false
	}
	if len(parts) > 1 {
		g.Task = parts[1]
		if host == "www.youtube.com" && playVideo.MatchString(g.Task) {
			g.Media = "video"
			// Use a results page for a specific topic and the home page for an open choice.
			topic := strings.TrimSpace(playVideo.ReplaceAllString(g.Task, ""))
			if !regexp.MustCompile(`(?i)^(?:(?:me|a|an|some|some kind of|any|random|interesting|good|funny|cool|new|one|video|videos|something|it) *)+$`).MatchString(topic) && topic != "" {
				g.URL += "results?search_query=" + url.QueryEscape(topic)
			}
		} else if !appVerb.MatchString(g.Task) {
			return goal{}, false
		}
	}
	return g, true
}
func parseGoal(prompt, focus string) (goal, bool) {
	p := cleanCommand(prompt)
	if p == "" || len(p) > 700 || noDesktop.MatchString(p) || sensitive(p) || powerRequest.MatchString(p) {
		return goal{}, false
	}
	if action, ok := playback(p, focus); ok && (!strings.EqualFold(focus, "spotify") || mentioned(p, "apple music")) {
		return goal{App: "Apple Music", Task: p, Media: action}, true
	}
	if m := browserEnd.FindStringSubmatch(p); m != nil && openVerb.MatchString(p) {
		return browserGoal(m[1], strings.TrimSuffix(p, m[0]))
	}
	if openVerb.MatchString(p) {
		parts := goalJoin.Split(openVerb.ReplaceAllString(p, ""), 2)
		app := strings.TrimSpace(parts[0])
		tail := ""
		if len(parts) > 1 {
			tail = parts[1]
		}
		if browserKey(app) != "" {
			return browserGoal(app, tail)
		}
		if browserKey(focus) != "" && siteHost(app) != "" {
			return browserGoal(focus, openVerb.ReplaceAllString(p, ""))
		}
		if strings.EqualFold(app, "youtube") && playVideo.MatchString(tail) {
			return browserGoal("brave", "youtube and "+tail)
		}
		if appKey(app) == "applemusic" && tail != "" {
			if action, ok := playback(tail, "Apple Music"); ok {
				return goal{App: "Apple Music", Task: tail, Media: action}, true
			}
		}
		if strings.EqualFold(app, "apple music") && tail == "" {
			return goal{App: "Apple Music"}, true
		}
		if tail != "" && validApp(app) && siteHost(app) == "" && !steamWord.MatchString(app) && appVerb.MatchString(tail) && (!openVerb.MatchString(tail) || callCommand.MatchString(tail) || strings.HasPrefix(strings.ToLower(tail), "go to ")) && !uiCue.MatchString(tail) {
			if musicAsk.MatchString(tail) && !strings.EqualFold(app, "apple music") && !strings.EqualFold(app, "spotify") {
				return goal{}, false
			}
			return insideGoal(app, tail)
		}
	}
	if m := inAppGoal.FindStringSubmatch(p); m != nil && validApp(m[1]) && siteHost(m[1]) == "" {
		return insideGoal(m[1], m[2])
	}
	if callCommand.MatchString(p) && (mentioned(p, "discord") || strings.EqualFold(focus, "discord")) {
		return insideGoal("Discord", p)
	}
	if musicAsk.MatchString(p) || regexp.MustCompile(`(?i)^(play|pause|resume|skip|stop|next|previous)$`).MatchString(p) && focus != "" {
		if browserKey(focus) != "" && playVideo.MatchString(p) && !mentioned(p, "music") {
			return insideGoal(focus, p)
		}
		if strings.EqualFold(focus, "spotify") && !mentioned(p, "apple music") {
			return insideGoal(focus, p)
		}
		return insideGoal("Apple Music", p)
	}
	if validApp(focus) && strings.HasPrefix(strings.ToLower(p), "go to ") && siteHost(openVerb.ReplaceAllString(p, "")) == "" {
		return insideGoal(focus, p)
	}
	if validApp(focus) && !openVerb.MatchString(p) && appVerb.MatchString(p) && !trailingApp.MatchString(p) && !strings.HasPrefix(strings.ToLower(p), "show me ") && !strings.HasPrefix(strings.ToLower(p), "find ") && (!playVideo.MatchString(p) || mentioned(p, "video") || mentioned(p, "playlist")) {
		return insideGoal(focus, p)
	}
	return goal{}, false
}
func insideGoal(app, body string) (goal, bool) {
	g := goal{App: app, Task: body}
	if m := callCommand.FindStringSubmatch(body); m != nil {
		g.Contact = m[1]
	}
	if action, ok := playback(body, app); ok && appKey(app) == "applemusic" {
		g.Media = action
		return g, true
	}
	if strings.EqualFold(app, "apple music") && regexp.MustCompile(`(?i)^(play|pause|resume|skip|stop|next|previous)$`).MatchString(body) {
		g.Media = strings.ToLower(body)
	}
	if strings.EqualFold(app, "apple music") && musicAsk.MatchString(body) {
		g.Media = strings.ToLower(strings.Fields(body)[0])
		if mentioned(body, "playlist") || g.Media == "shuffle" {
			g.Media = "playlist"
		}
		if g.Media == "put" || g.Media == "start" {
			g.Media = "play"
		}
	} else if browserKey(app) != "" && playVideo.MatchString(body) {
		g.Media = "video"
	}
	return g, true
}
func classify(prompt, focus string) toolRequest {
	p := cleanCommand(prompt)
	if noDesktop.MatchString(p) || strings.HasPrefix(p, "/search ") || len(p) > 1600 {
		return toolRequest{}
	}
	if askScreen.MatchString(p) && viewVerb.MatchString(p) {
		return toolRequest{Screen: true}
	}
	_, g := parseGoal(p, focus)
	_, ui, _ := interactionPlan(p)
	direct := desktopIntent.MatchString(p) || goalVerb.MatchString(p) && !strings.HasPrefix(strings.ToLower(p), "get ") || uiStart.MatchString(p) && uiCue.MatchString(p) || callCommand.MatchString(p)
	return toolRequest{Agent: g || ui || desktopRequest(p) || direct || powerRequest.MatchString(p) || wantsDraft(task{Agent: true, Prompt: p})}
}

type controlView struct {
	Label, Kind string
	Selected    bool
}
type appView struct {
	Controls                         []controlView
	Host                             string
	Calling, Contact, Video, Playing bool
}
type driver struct {
	launch  func(context.Context, goal) (windowRef, error)
	observe func(context.Context, windowRef, goal) (appView, error)
	press   func(context.Context, windowRef, string, string) error
	media   func(context.Context, string, string) bool
}

var riskyControl = regexp.MustCompile(`(?i)\b(?:send|message|share|buy|order|pay|purchase|subscribe|delete|remove|install|download|upload|accept|agree|grant|unlock|submit|post|publish|call|invite|join|disconnect|mute|report|block|allow|admin|sign|account|settings|permissions|save|reset|clear|close|quit|camera|microphone|record|stream|confirm|create|edit|cancel|connect|checkout|start trial|upgrade)\b`)
var callButton = regexp.MustCompile(`(?i)^(?:start (?:a )?(?:voice |audio )?call|voice call|call)$`)
var unsafeContact = regexp.MustCompile(`(?i)^(?:my |a |some |all )?(?:friend[s]?|someone|anyone|everybody|everyone|them|him|her|group|people|contacts?)$`)

func selectControl(ctx context.Context, t task, g goal, v appView, history []string) (string, error) {
	var labels []string
	var exact string
	play := ""
	for _, c := range v.Controls {
		label := strings.TrimSpace(c.Label)
		if label == "" || len(label) > 100 || c.Selected || sensitiveControl.MatchString(label) || sensitive(label) || contains(history, label) {
			continue
		}
		if g.Contact != "" {
			if v.Contact && callButton.MatchString(label) {
				exact = label
			}
			if !v.Contact && strings.EqualFold(label, g.Contact) {
				exact = label
			}
			continue
		}
		if riskyControl.MatchString(label) {
			continue
		}
		if g.Media == "video" && len(history) > 0 && !strings.EqualFold(label, "play (k)") && !strings.EqualFold(label, "play") {
			continue
		}
		if g.Media == "video" && len(history) == 0 && c.Kind != "link" && !strings.EqualFold(label, "play") && !strings.EqualFold(label, "play (k)") {
			continue
		}
		if g.Media == "video" && c.Kind == "link" && len(label) < 12 {
			continue
		}
		if (g.Media == "play" || g.Media == "resume" || g.Media == "playlist" && len(history) > 0 || g.Media == "video" && len(history) > 0) && regexp.MustCompile(`(?i)^(play( all)?|shuffle|play \(k\))$`).MatchString(label) {
			if play == "" || strings.EqualFold(label, "play") {
				play = label
			}
		}
		if mentioned(g.Task, label) && len(label) > 2 {
			exact = label
		}
		if !contains(labels, label) && len(labels) < 85 {
			labels = append(labels, label)
		}
	}
	if play != "" {
		return play, nil
	}
	if exact != "" {
		return exact, nil
	}
	if g.Contact != "" {
		return "", errors.New("I couldn't verify the named contact and call button. Open the direct conversation in the app first.")
	}
	if len(labels) > 0 {
		if err := checkLocalModel(ctx, t.Model, false); err != nil {
			return "", err
		}
		i, err := chooseLocal(ctx, t.conversation, fmt.Sprintf("Choose one visible control to make progress on %q in %s. Already used %q. Pick only navigation or playback, no unrelated actions. For an unspecified video choose an interesting video title, for music prefer a playlist then Play. Return no selection when uncertain or already done.", g.Task, g.App, history), labels, 1)
		if err != nil {
			return "", err
		}
		if len(i) == 1 {
			return labels[i[0]], nil
		}
	}
	return "", errors.New("I couldn't identify a safe next control. Share the app window for a visual check.")
}
func (d *desktopTools) drive(ctx context.Context, t task, g goal, send func(event)) error {
	if !d.enabled.Load() {
		return errors.New("Agent Mode is off.")
	}
	if g.Contact != "" && (!simpleTarget.MatchString(g.Contact) || unsafeContact.MatchString(g.Contact) || joins.MatchString(g.Contact)) {
		return errors.New("Name one specific contact before starting a call.")
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	if d.escape != nil {
		go func() {
			ticker := time.NewTicker(60 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if d.escape() || !d.enabled.Load() {
						cancel()
						return
					}
				}
			}
		}()
	}
	phase := func(s string) { send(event{Kind: "phase", Text: "Agent · " + s}) }
	verify := func(s string) { send(event{Kind: "action", Text: s, Verified: true}) }
	a := d.driver
	directMedia := g.Media != "" && g.Media != "video" && g.Media != "playlist" && g.Media != "album"
	if directMedia {
		phase("Checking the current music session")
		if a.media(ctx, g.App, g.Media) {
			send(event{Kind: "focus", Text: g.App})
			verify("Apple Music · " + map[string]string{"play": "Playing", "pause": "Paused", "resume": "Playing", "next": "Next track", "skip": "Next track", "previous": "Previous track"}[g.Media])
			return nil
		}
		if g.Media != "play" && g.Media != "resume" && g.Media != "pause" {
			return errors.New("The track change wasn't confirmed. Check the current queue.")
		}
	}
	phase("Looking for " + g.App)
	w, err := a.launch(ctx, g)
	if err != nil {
		return err
	}
	if ctx.Err() != nil || !d.enabled.Load() {
		return errors.New("Agent stopped.")
	}
	send(event{Kind: "focus", Text: g.App})
	verify(g.App + " window visible")
	if g.URL == "" && g.Task == "" {
		return nil
	}
	if g.Media == "album" || g.Media == "playlist" {
		return d.collection(ctx, t, w, g, send)
	}
	if directMedia && g.Media == "pause" {
		return errors.New("Apple Music didn't confirm pause. Check the active player.")
	}
	var history []string
	for n := 0; n <= 4; n++ {
		if ctx.Err() != nil || !d.enabled.Load() {
			return errors.New("Agent stopped.")
		}
		phase("Checking " + g.App)
		if directMedia && n > 0 && a.media(ctx, g.App, "status") {
			verify("Windows reports media playing in " + g.App)
			return nil
		}
		v, err := a.observe(ctx, w, g)
		if err != nil {
			if n == 0 {
				return d.offerView(ctx, t, w, g, err, send)
			}
			return err
		}
		if directMedia && v.Playing {
			verify("Apple Music shows the Pause control")
			return nil
		}
		if directMedia && n > 0 && strings.EqualFold(history[n-1], "play") {
			return errors.New("I pressed Play but couldn't verify playback.")
		}
		if g.Media == "video" && g.URL == "" && v.Host != "youtube.com" {
			return errors.New("I couldn't verify an active YouTube tab in this browser.")
		}
		if g.URL != "" {
			u, _ := url.Parse(g.URL)
			if strings.TrimPrefix(v.Host, "www.") != strings.TrimPrefix(u.Hostname(), "www.") {
				reason := errors.New("The browser opened, but I couldn't verify " + u.Hostname() + " in its address bar.")
				if n == 0 {
					g.Task = ""
					return d.offerView(ctx, t, w, g, reason, send)
				}
				return reason
			}
			if n == 0 {
				verify(u.Hostname() + " visible in " + g.App)
			}
			if g.Task == "" {
				return nil
			}
		}
		if g.Media == "video" && n == 0 && v.Video && v.Playing && g.URL == "" {
			return errors.New("A video is already playing. Name the site or video you want next.")
		}
		if g.Media == "video" && v.Video && v.Playing && n > 0 {
			verify("YouTube player shows active playback")
			return nil
		}
		if g.Contact != "" && v.Calling {
			if v.Contact && n > 0 && callButton.MatchString(history[n-1]) {
				verify("Call controls visible for " + g.Contact + ". Answer status unknown.")
				return nil
			}
			return errors.New("A call may already be active. I stopped before starting another one.")
		}
		if n > 0 && g.Media == "" && g.Contact == "" {
			for _, c := range v.Controls {
				if c.Selected && strings.EqualFold(c.Label, history[n-1]) && mentioned(g.Task, c.Label) {
					verify(c.Label + " selected")
					return nil
				}
			}
		}
		if n == 4 || g.Media == "video" && n >= 2 || g.Contact != "" && n > 0 && callButton.MatchString(history[n-1]) {
			break
		}
		phase("Choosing a visible control")
		label, err := selectControl(ctx, t, g, v, history)
		if err != nil {
			if n == 0 {
				return d.offerView(ctx, t, w, g, err, send)
			}
			return err
		}
		if ctx.Err() != nil || !d.enabled.Load() {
			return errors.New("Agent stopped.")
		}
		phase("Review " + label)
		if callButton.MatchString(label) && g.Contact == "" {
			return errInteraction
		}
		if err := a.press(ctx, w, label, g.Contact); err != nil {
			return err
		}
		send(event{Kind: "action", Text: g.App + " · " + label})
		history = append(history, label)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d.pause):
		}
	}
	return errors.New("I reached the action limit without verifying the result.")
}

// When Windows accessibility is incomplete, offer a fresh view of the same
// window. No capture before consent and never retry a dispatched click.
func (d *desktopTools) offerView(ctx context.Context, t task, w windowRef, g goal, cause error, send func(event)) error {
	if d.screen == nil || g.Contact != "" || ctx.Err() != nil || w.Handle == 0 || !d.enabled.Load() {
		return cause
	}
	if err := checkVision(ctx, t.Model); err != nil {
		return fmt.Errorf("%w %s", cause, err)
	}
	_, err := d.screen.gate.review(ctx, screenReview{App: w.App}, func(e event) { e.Kind = "offerWindow"; send(e) })
	if err != nil {
		return cause
	}
	if ctx.Err() != nil || !d.enabled.Load() {
		return errors.New("Stopped before sharing.")
	}
	t.Screen = &w
	if g.Task != "" {
		t.Prompt = g.Task
	} else {
		t.Prompt = "Only report which site is visible and whether it is " + g.URL
		t.Agent = false
	}
	return d.see(ctx, t, send)
}
