package main

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

type interaction struct {
	App, Action, Target, Text string
}

var (
	inApp            = regexp.MustCompile(`(?i)^(?:in|on|inside) (.+?)[ ,]+(?:please )?((?:click|press|tap|type|enter|fill|search|find|select) .+)$`)
	launchApp        = regexp.MustCompile(`(?i)^(?:open|launch|start|bring up|go to) (.+?)(?:, *| (?:and then|and|then) | )(?:(?:then|and) )?((?:click|press|tap|type|enter|fill|search|find|select) .+)$`)
	trailingApp      = regexp.MustCompile(`(?i)^(.+) (?:inside|in|on) (?:the )?([\pL\pN ._-]{1,48})$`)
	appSearch        = regexp.MustCompile(`(?i)^search (.+?) for (.+)$`)
	uiStart          = regexp.MustCompile(`(?i)^(?:click|press|tap|type|enter|fill|search|find|select) `)
	uiCue            = regexp.MustCompile(`(?i)\b(?:click|press|tap|type|enter|fill)\b`)
	uiJoin           = regexp.MustCompile(`(?i)(?:, *| +(?:and then|then|and) +)(?:(?:and|then) )?(click|press|tap|type|enter|fill|search|find|select) `)
	buttonCommand    = regexp.MustCompile(`(?i)^(?:click|press|tap|select) (?:on )?(?:the )?(.+?)(?: button)?$`)
	typeCommand      = regexp.MustCompile(`(?i)^(?:enter|type) ("[^"]+"|.+?) (?:into|in|inside) (?:the )?(.+)$`)
	fillCommand      = regexp.MustCompile(`(?i)^fill (?:the )?(.+?) with (.+)$`)
	searchCommand    = regexp.MustCompile(`(?i)^(?:search(?: for)?|find) (.+)$`)
	appName          = regexp.MustCompile(`^[\pL\pN][\pL\pN _.-]{0,47}$`)
	sensitiveControl = regexp.MustCompile(`(?i)\b(?:password|passcode|sign in|log in|verification code|one.time|2fa|credit card|cvv|recovery|security code|token|payment|pin|secret|address bar)\b`)
	fieldSuffix      = regexp.MustCompile(`(?i) (?:text )?(?:field|box|bar|input)$`)
	errInteraction   = errors.New("I couldn't identify the app, control and action. Nothing was run. Try “In Steam, click Library then type \"Rob Run\" into Search”.")
)

func unquoteUI(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == 39 && s[len(s)-1] == 39) {
		return s[1 : len(s)-1]
	}
	return s
}

// Never split an instruction inside quoted input.
func interactionParts(p string) []string {
	var parts []string
	start := 0
	for _, m := range uiJoin.FindAllStringSubmatchIndex(p, -1) {
		if strings.Count(p[:m[0]], `"`)%2 != 0 {
			continue
		}
		parts = append(parts, p[start:m[0]])
		start = m[2]
	}
	return append(parts, p[start:])
}

func validApp(app string) bool {
	if strings.HasPrefix(appKey(app), "nordpass") || !appName.MatchString(app) || strings.Contains(app, "..") || strings.Contains(app, " and ") {
		return false
	}
	switch strings.TrimSuffix(strings.ToLower(strings.ReplaceAll(app, " ", "")), ".exe") {
	case "cmd", "powershell", "powershell_ise", "pwsh", "terminal", "windowsterminal", "conhost", "regedit", "run", "credentialui", "consent", "echo", "explorer", "taskmgr", "wt", "wscript", "cscript", "mmc", "systemsettings", "keepass", "bitwarden", "1password":
		return false
	}
	return true
}

func makeInteraction(i interaction) (desktopStep, error) {
	if !validApp(i.App) || i.Target == "" || len(i.Target) > 100 || len(i.Text) > 1024 || sensitiveControl.MatchString(i.Target) || sensitive(i.Text) || strings.IndexFunc(i.App+i.Target+i.Text, unicode.IsControl) >= 0 {
		return desktopStep{}, errInteraction
	}
	var label string
	switch i.Action {
	case "click":
		label = "Press " + i.Target
	case "type":
		if strings.TrimSpace(i.Text) == "" {
			return desktopStep{}, errInteraction
		}
		label = "Fill " + i.Target
	default:
		return desktopStep{}, errInteraction
	}
	return desktopStep{ID: "interact", Label: i.App + " · " + label, UI: i}, nil
}

// Explicit UI commands take priority over old app and web shortcuts.
// A malformed chain fails before even its first app is opened.
func interactionPlan(prompt string) ([]desktopStep, bool, error) {
	p := prefixRequest.ReplaceAllString(strings.TrimSpace(prompt), "")
	p = strings.TrimRight(strings.NewReplacer("“", "\"", "”", "\"").Replace(p), ".!?")
	var app, body string
	launch := false
	switch {
	case inApp.MatchString(p):
		m := inApp.FindStringSubmatch(p)
		app, body = m[1], m[2]
	case launchApp.MatchString(p):
		m := launchApp.FindStringSubmatch(p)
		app, body, launch = m[1], m[2], true
		if steamWord.MatchString(app) && strings.HasPrefix(strings.ToLower(body), "select ") && !uiCue.MatchString(body) {
			return nil, false, nil
		}
	case uiStart.MatchString(p):
		if m := appSearch.FindStringSubmatch(p); m != nil && !strings.HasPrefix(strings.ToLower(p), "search for ") {
			app, body = m[1], "search for "+m[2]
		} else if m := trailingApp.FindStringSubmatch(p); m != nil {
			body, app = m[1], m[2]
		} else if uiCue.MatchString(p) {
			return nil, true, errInteraction
		} else {
			return nil, false, nil
		}
	default:
		return nil, false, nil
	}
	app = strings.TrimSpace(app)
	if !uiCue.MatchString(body) && (siteHost(app) != "" || strings.EqualFold(app, "browser") || strings.EqualFold(app, "the browser") || strings.Contains(strings.ToLower(app), "web")) {
		return nil, false, nil
	}
	if len(p) > 1600 || noDesktop.MatchString(p) || !validApp(app) || sensitive(p) || strings.Count(body, `"`)%2 != 0 {
		return nil, true, errInteraction
	}
	var steps []desktopStep
	if launch {
		start, flex := oneCommand("open " + app)
		if flex || len(start) != 1 || start[0].URL != "" || start[0].ID == "game" || start[0].ID == "account" || start[0].ID == "shutdown" {
			return nil, true, errInteraction
		}
		steps = append(steps, start[0])
	}
	lastField := ""
	for _, part := range interactionParts(body) {
		i := interaction{App: app}
		switch {
		case typeCommand.MatchString(part):
			m := typeCommand.FindStringSubmatch(part)
			i.Action, i.Target, i.Text = "type", unquoteUI(m[2]), unquoteUI(m[1])
		case lastField != "" && strings.HasPrefix(strings.ToLower(part), "type "):
			i.Action, i.Target, i.Text = "type", lastField, unquoteUI(part[5:])
		case fillCommand.MatchString(part):
			m := fillCommand.FindStringSubmatch(part)
			i.Action, i.Target, i.Text = "type", unquoteUI(m[1]), unquoteUI(m[2])
		case searchCommand.MatchString(part):
			i.Action, i.Target, i.Text = "type", "Search", unquoteUI(searchCommand.FindStringSubmatch(part)[1])
		case buttonCommand.MatchString(part):
			i.Action, i.Target = "click", unquoteUI(buttonCommand.FindStringSubmatch(part)[1])
		default:
			return nil, true, errInteraction
		}
		lastField = ""
		isField := fieldSuffix.MatchString(i.Target) || strings.EqualFold(i.Target, "search")
		if i.Action == "type" || isField {
			i.Target = fieldSuffix.ReplaceAllString(i.Target, "")
		}
		if i.Action == "click" && isField {
			lastField = i.Target
		}
		step, err := makeInteraction(i)
		if err != nil {
			return nil, true, err
		}
		steps = append(steps, step)
	}
	if len(steps) > maxActions {
		return nil, true, errInteraction
	}
	return steps, true, nil
}

func controlReceipt(result string) (string, bool, error) {
	switch result {
	case "typed":
		return "text verified in field", true, nil
	case "selected":
		return "selection verified", true, nil
	case "toggled":
		return "switch change verified", true, nil
	case "focused":
		return "field focus verified", true, nil
	case "invoked":
		return "press requested, outcome unverified", false, nil
	}
	return "", false, errors.New("No result from Windows. Check the app before retrying.")
}
