package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const maxActions = 8

var (
	inferredWorkspace = regexp.MustCompile(`(?i)^(?:get me ready for|set me up for|help me prepare for|set up|prepare|start) .*\b(?:study|math|writing|homework|drawing|school|planning|coding|project|workspace|lesson|practice|session)\b`)
	goalVerb          = regexp.MustCompile(`(?i)^(?:open|start|launch|bring up|go to|run|visit|play|prepare|set up|load|pull up|take me to|fire up|switch to|get|put on|i want to play|let's play|find .* on|i need you to|show me .* on|i'd like you to)\b`)
	joins             = regexp.MustCompile(`(?i)(?:,|;|\b(?:and|then|also|after that|followed by|before|while|plus)\b)`)
	profileCue        = regexp.MustCompile(`(?i)\b(?:account|profile|select|switch to|sign in as|log in as|choose)\b`)
	gameCue           = regexp.MustCompile(`(?i)\b(?:game|launch|play|run|start|open)\b`)
	steamWord         = regexp.MustCompile(`(?i)\bsteam\b`)
	simpleTarget      = regexp.MustCompile(`^[\pL\pN@][\pL\pN_ .'’()+@-]{0,90}$`)
	errPlan           = errors.New("I couldn't match every requested step to an available action. Nothing was run.")
)

type proposal struct{ Action, Target, Site string }

func needsPlan(p string, steps []desktopStep) bool {
	p = prefixRequest.ReplaceAllString(p, "")
	if len(p) > 800 || sensitive(p) || noDesktop.MatchString(p) || !goalVerb.MatchString(p) || powerRequest.MatchString(p) {
		return false
	}
	if len(steps) == 1 && steps[0].ID == "game" && !profileCue.MatchString(p) && !joins.MatchString(steps[0].Name) {
		return false
	}
	if len(steps) == 0 {
		return true
	}
	for _, s := range steps {
		if s.ID == "game" && joins.MatchString(s.Name) || s.ID == "unsupported" || s.ID == "shortcut" && (joins.MatchString(s.Name) || strings.Contains(s.Name, " to ")) {
			return true
		}
	}
	if (steamWord.MatchString(p) || gameCue.MatchString(p) && strings.Contains(strings.ToLower(p), "account")) && profileCue.MatchString(p) && !hasStep(steps, "account") {
		return true
	}
	if len(steps) == 1 && joins.MatchString(p) && (steps[0].URL == "" || strings.HasSuffix(steps[0].URL, "/")) {
		return true
	}
	if len(steps) == 1 && (steps[0].ID == "steam" || steps[0].ID == "github") && len(strings.Fields(p)) > 3 {
		return true
	}
	return false
}
func hasStep(steps []desktopStep, id string) bool {
	for _, s := range steps {
		if s.ID == id {
			return true
		}
	}
	return false
}

// The local model only sees this turn's direct request. Targets must be
// literal phrases. URLs, commands and process arguments are never model output.
func mentioned(p, phrase string) bool {
	if phrase == "" || len(phrase) > 160 {
		return false
	}
	return regexp.MustCompile(`(?i)(^|[^\pL\pN_])` + regexp.QuoteMeta(phrase) + `($|[^\pL\pN_])`).MatchString(p)
}
func compilePlan(p string, proposals []proposal) ([]desktopStep, error) {
	if len(proposals) == 0 || len(proposals) > maxActions || sensitive(p) || noDesktop.MatchString(p) {
		return nil, errPlan
	}
	var out []desktopStep
	profile := ""
	namedProfile := (steamWord.MatchString(p) || gameCue.MatchString(p) && strings.Contains(strings.ToLower(p), "account")) && profileCue.MatchString(p)
	for _, a := range proposals {
		target := strings.TrimSpace(a.Target)
		site := strings.ToLower(strings.TrimSpace(a.Site))
		if !mentioned(p, target) || site != "" && !mentioned(p, site) {
			return nil, errPlan
		}
		var steps []desktopStep
		switch a.Action {
		case "open":
			if !simpleTarget.MatchString(target) || joins.MatchString(target) {
				return nil, errPlan
			}
			steps, _ = oneCommand("open " + target)
			if len(steps) != 1 {
				return nil, errPlan
			}
			switch steps[0].ID {
			case "unsupported", "account", "game", "shutdown", "cs2":
				return nil, errPlan
			}
		case "account":
			if !namedProfile || !simpleTarget.MatchString(target) || profile != "" || hasStep(out, "game") {
				return nil, errPlan
			}
			if !hasStep(out, "steam") {
				out = append(out, desktopStep{ID: "steam", Label: "Steam"})
			}
			profile = target
			steps = []desktopStep{{ID: "account", Name: target, Label: "Steam account · " + target}}
		case "game":
			if !simpleTarget.MatchString(target) || !gameCue.MatchString(p) || (!steamWord.MatchString(p) && knownGame(target) == "" && !strings.Contains(strings.ToLower(p), "play")) || namedProfile && profile != "" && hasStep(out, "game") {
				return nil, errPlan
			}
			if namedProfile && profile == "" {
				return nil, errPlan
			}
			steps = []desktopStep{gameStep(target, profile)}
		case "search", "channel":
			if siteHost(site) == "" || !simpleTarget.MatchString(target) {
				return nil, errPlan
			}
			verb := "go to"
			if a.Action == "search" {
				verb = "search for"
			}
			steps = navigation("open " + site + " and " + verb + " " + target)
		case "repository":
			if !mentioned(p, "github") || strings.ContainsAny(target, "?#:") {
				return nil, errPlan
			}
			steps, _ = oneCommand("open github and go to repositories then go to " + target)
			if len(steps) != 1 || steps[0].ID != "repo" {
				return nil, errPlan
			}
		case "music":
			if !mentioned(p, "apple music") {
				return nil, errPlan
			}
			switch strings.ToLower(target) {
			case "play", "pause", "resume", "next", "previous", "skip":
			default:
				return nil, errPlan
			}
			steps, _ = oneCommand(target + " Apple Music")
		default:
			return nil, errPlan
		}
		if len(steps) != 1 || steps[0].ID == "unsupported" {
			return nil, errPlan
		}
		out = append(out, steps...)
	}
	if namedProfile && profile == "" || len(out) > maxActions {
		return nil, errPlan
	}
	if len(out) == 1 && joins.MatchString(p) && (out[0].URL == "" || strings.HasSuffix(out[0].URL, "/")) && out[0].ID != "game" {
		return nil, errPlan
	}
	return out, nil
}

const plannerInstruction = `Plan this Windows request in order using only the listed actions. Return JSON with steps. Each step has action, target and site. Copy target exactly from the user's words, excluding verbs. site is empty unless searching or navigating a channel, when it must be a site named by the user. open = named app, folder or site. game = Steam game title. account = Steam profile display name, always before game. channel = handle on a named site. search = search words on a named site. repository = GitHub repo. music = Apple Music playback verb. A destination includes opening its site. Account includes opening Steam. Do not invent a target, run code or omit tasks. Use an empty list if unsupported. Example for "Fire up Discord and play My Game on Steam as the Example account": {"steps":[{"action":"open","target":"Discord","site":""},{"action":"account","target":"Example","site":""},{"action":"game","target":"My Game","site":""}]}`

func propose(ctx context.Context, c conversation, p, feedback string) ([]proposal, error) {
	str := map[string]any{"type": "string"}
	step := map[string]any{"type": "object", "properties": map[string]any{"action": map[string]any{"type": "string", "enum": []string{"open", "account", "game", "channel", "search", "repository", "music"}}, "target": str, "site": str}, "required": []string{"action", "target", "site"}, "additionalProperties": false}
	schema := map[string]any{"type": "object", "properties": map[string]any{"steps": map[string]any{"type": "array", "maxItems": maxActions, "items": step}}, "required": []string{"steps"}, "additionalProperties": false}
	opts := chatOptions(c, runtime.NumCPU())
	opts["temperature"] = 0
	opts["num_predict"] = 512
	data := map[string]any{"model": c.Model, "stream": false, "format": schema, "options": opts, "keep_alive": "5m", "messages": []message{{Role: "system", Content: plannerInstruction + feedback}, {Role: "user", Content: p}}}
	if strings.HasPrefix(c.Model, "gemma4:") || strings.HasPrefix(c.Model, "qwen3:") {
		data["think"] = false
	}
	body, err := request(ctx, "chat", data)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var reply struct{ Message message }
	if err = json.NewDecoder(io.LimitReader(body, 32<<10)).Decode(&reply); err != nil {
		return nil, err
	}
	var obj struct{ Steps []proposal }
	err = json.Unmarshal([]byte(reply.Message.Content), &obj)
	return obj.Steps, err
}

func localPlan(ctx context.Context, c conversation, p string, original []desktopStep, send func(event)) ([]desktopStep, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	feedback := ""
	for i := 1; i <= 2; i++ {
		send(event{Kind: "phase", Text: fmt.Sprintf("Agent · Planning locally · attempt %d/2", i)})
		actions, err := propose(ctx, c, p, feedback)
		if err != nil {
			if ctx.Err() != nil {
				return nil, errors.New("Local planning stopped or timed out. Nothing was run.")
			}
			feedback = " Return only a valid JSON steps object."
			continue
		}
		plan, err := compilePlan(p, actions)
		if err == nil && preservesSteps(original, plan) {
			return plan, nil
		}
		feedback = " Rebuild the plan. Use exact target words from the request and a named site for each search or channel. Put the Steam account before the game."
		if err == nil {
			feedback += " You omitted an action. Include every requested destination in order."
		}
		if len(actions) > 0 && len(actions) <= maxActions {
			var kinds []string
			for _, a := range actions {
				if simpleTarget.MatchString(a.Action) && len(a.Action) < 16 {
					kinds = append(kinds, a.Action)
				}
			}
			feedback += " Rejected action sequence: " + strings.Join(kinds, ", ") + "."
		}
	}
	return nil, errPlan
}

func preservesSteps(original, plan []desktopStep) bool {
	for _, s := range original {
		switch s.ID {
		case "shortcut":
			if !joins.MatchString(s.Name) && len(strings.Fields(s.Name)) == 1 {
				found := false
				for _, candidate := range plan {
					if strings.EqualFold(s.Name, candidate.Name) {
						found = true
					}
				}
				if !found {
					return false
				}
			}
			continue
		case "steam":
			if !hasStep(plan, "steam") && !hasStep(plan, "game") {
				return false
			}
			continue
		case "unsupported", "browser", "site", "github", "youtube", "search_tab":
			continue
		case "cs2":
			if hasStep(plan, "game") {
				continue
			}
		default:
		}
		if !hasStep(plan, s.ID) {
			return false
		}
	}
	return true
}
