package main

import (
	"regexp"
	"strings"
)

var (
	chainSep      = regexp.MustCompile("(?i)(?:,\\s*|\\s+(?:and then|then|and)\\s+)(?:then |and )?(open|launch|start|run|play|pause|resume|skip|move|visit)\\s+")
	steamFlow     = regexp.MustCompile("(?i)^(?:open|launch|start|run) steam(?:\\s*[, ]\\s*(?:and then |then |and )?(?:select|switch to|choose|use) (?:the |my )?(?:account )?([\\pL\\pN_. -]+?)(?: account)?)?(?:\\s*[, ]\\s*(?:and then |then |and )?(?:open|launch|play|run|start) (?:the game )?(.+))?$")
	repoFlow      = regexp.MustCompile("(?i)^(?:open|visit|go to) github(?:\\s*[, ]\\s*(?:and then |then |and )?(?:go to |open |visit )?(?:my |the )?(?:repositories|repos|repository|repo))?(?:\\s*[, ]\\s*(?:and then |then |and )?(?:go to |open |visit |find )?(?:the )?([a-z0-9_. -]+(?:/[a-z0-9_.-]+)?))?$")
	musicFlow     = regexp.MustCompile("(?i)^(?:open |launch |start |play |pause |resume |skip |next |previous |stop |put on ).*apple music")
	prefixRequest = regexp.MustCompile("(?i)^(?:(?:hey |hi )?echo[, ]+)?(?:(?:can|could|would|will) you |i want you to )?(?:please )?")
	repoName      = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9._-]*$")
)

func sequence(prompt string) ([]desktopStep, bool) {
	p := prefixRequest.ReplaceAllString(strings.TrimRight(strings.Join(strings.Fields(prompt), " "), ".!?"), "")
	if len(p) > 800 || noDesktop.MatchString(p) || powerRequest.MatchString(p) {
		return desktopChoices(prompt)
	}
	if inferredWorkspace.MatchString(p) && !joins.MatchString(p) && !sensitive(p) {
		if direct, flex := desktopChoices(prompt); len(direct) > 0 && direct[0].ID != "shortcut" {
			return direct, flex
		}
		return desktopChoices("Set up a study session")
	}
	p = browserLead.ReplaceAllString(p, "$1 ")
	if steps := simpleList(p); len(steps) > 0 {
		return steps, false
	}
	p = newDestination.ReplaceAllStringFunc(p, func(phrase string) string {
		site := newDestination.FindStringSubmatch(phrase)[1]
		if siteHost(site) != "" {
			return " then visit " + site
		}
		return phrase
	})
	var all []desktopStep
	for p != "" {
		piece := p
		if cut := chainSep.FindStringSubmatchIndex(p); cut != nil {
			// Keep account and game commands together. Other independent actions
			// remain separate so one recognized name cannot hide another.
			left := strings.ToLower(p[:cut[0]])
			right := p[cut[2]:]
			nextPart := chainSep.Split(right, 2)[0]
			isSite := navigation(nextPart) != nil
			steam := steamFlow.MatchString(left) && !isSite
			if steam {
				for _, app := range shortcuts {
					if app.ID != "cs2" && app.names.MatchString(nextPart) {
						steam = false
						break
					}
				}
				if strings.HasPrefix(strings.ToLower(nextPart), "play ") || strings.Contains(left, "account") || strings.Contains(left, "select ") {
					steam = true
				}
			}
			repo := strings.Contains(left, "github") && strings.Contains(left, "repo")
			nav := navStart.FindStringSubmatch(left)
			child := nav != nil && siteHost(nav[1]) != "" && !isSite && (channelWord.MatchString(nextPart) || strings.Contains(nextPart, " @"))
			if steam || repo && !isSite || child {
				if next := chainSep.FindStringSubmatchIndex(p[cut[1]:]); next != nil {
					i := cut[1]
					cut = next
					cut[0] += i
					cut[2] += i
				} else {
					cut = nil
				}
			}
			if cut != nil {
				piece = p[:cut[0]]
				p = p[cut[2]:]
			} else {
				p = ""
			}
		} else {
			p = ""
		}
		if len(all) > 0 && all[len(all)-1].ID == "music" && regexp.MustCompile("(?i)^(play|pause|resume|skip|next|previous) (?:music|some music|a song|a track|the song)$").MatchString(piece) {
			piece += " on Apple Music"
		}
		steps, plan := oneCommand(piece)
		if plan && len(all) == 0 && p == "" {
			return steps, true
		}
		if plan || len(steps) == 0 {
			if len(all) == 0 && p == "" {
				return desktopChoices(prompt)
			}
			steps = []desktopStep{{ID: "unsupported", Label: "Unsupported step · " + piece}}
		}
		all = append(all, steps...)
	}
	return all, false
}
func oneCommand(p string) ([]desktopStep, bool) {
	if m := standaloneGame.FindStringSubmatch(p); m != nil && (knownGame(m[1]) != "" || steamSuffix.MatchString(p)) && !strings.Contains(strings.ToLower(m[1]), "account") {
		return []desktopStep{gameStep(m[1], "")}, false
	}
	if nav := navigation(p); nav != nil {
		return nav, false
	}
	lower := strings.ToLower(p)
	if m := steamFlow.FindStringSubmatch(p); m != nil {
		out := []desktopStep{{ID: "steam", Label: "Steam"}}
		if name := strings.TrimSpace(m[1]); name != "" {
			out = append(out, desktopStep{ID: "account", Name: name, Label: "Steam account · " + name})
		}
		if game := strings.TrimSpace(m[2]); game != "" {
			out = append(out, gameStep(steamSuffix.ReplaceAllString(game, ""), strings.TrimSpace(m[1])))
		}
		return out, false
	}
	if m := repoFlow.FindStringSubmatch(p); m != nil && (strings.Contains(lower, "repo") || strings.Contains(lower, "go to ") || strings.Contains(lower, "/")) {
		name := strings.TrimSpace(m[1])
		dest := "https://github.com/"
		if name == "" && strings.Contains(lower, "repo") {
			dest += "dashboard/repositories"
		}
		if name != "" {
			owner := "Matasoz350"
			if parts := strings.SplitN(name, "/", 2); len(parts) == 2 {
				owner, name = parts[0], parts[1]
			}
			name = strings.ReplaceAll(name, " ", "")
			if strings.EqualFold(owner, "Matasoz350") && strings.EqualFold(name, "sudokuduel") {
				name = "Sudoku1v1"
			}
			if !repoName.MatchString(owner) || !repoName.MatchString(name) {
				return nil, false
			}
			dest += owner + "/" + name
		}
		return []desktopStep{{ID: "repo", Label: dest, URL: dest}}, false
	}
	if musicFlow.MatchString(p) {
		if strings.HasPrefix(lower, "play ") && !regexp.MustCompile("^(?:play (?:some |my |the |a )?(?:music|song|track|next song|previous song) (?:on|in|using) |play (?:on |in )?)apple music$").MatchString(lower) {
			return []desktopStep{{ID: "unsupported", Label: "Apple Music only supports the current queue. Try Play music on Apple Music"}}, false
		}
		action := "open"
		for _, v := range []string{"pause", "stop", "next", "skip", "previous", "resume", "play", "put on"} {
			if strings.Contains(" "+lower+" ", " "+v+" ") {
				action = v
				break
			}
		}
		return []desktopStep{{ID: "music", Name: action, Label: "Apple Music · " + action}}, false
	}
	if strings.HasPrefix(lower, "open steam ") || strings.Contains(lower, "github and go to") {
		return []desktopStep{{ID: "unsupported", Label: p}}, false
	}
	return desktopChoices(p)
}
func sameGame(title, request string) bool {
	normalize := func(s string) string {
		return strings.ToLower(strings.Join(strings.Fields(strings.NewReplacer("-", " ", "™", "", "®", "").Replace(s)), " "))
	}
	a, b := normalize(title), normalize(request)
	return strings.ReplaceAll(a, " ", "") == strings.ReplaceAll(b, " ", "") || a == "counter strike 2" && (b == "cs2" || b == "counter strike" || b == "counter strike game" || b == "the counter strike game")
}

// A list can mix shortcuts, sites and folders. Looking for known words in the
// entire list used to discard any app with no built-in shortcut.
var listStart = regexp.MustCompile(`(?i)^(?:open|launch|start|bring up) (.+)$`)
var listJoin = regexp.MustCompile(`(?i)(?:,\s*(?:and )?| and (?:also )?| plus )`)
var complexItem = regexp.MustCompile(`(?i)\b(?:go to|launch|open|start|switch|select|account|play|pause|run game|then|move|search|find|visit|write|save|choose|use|turn off|shutdown|shut down|click|send|type|delete|close|channel|profile|log in|sign in)\b`)

func simpleList(p string) []desktopStep {
	m := listStart.FindStringSubmatch(p)
	if m == nil {
		return nil
	}
	items := listJoin.Split(m[1], -1)
	if len(items) < 2 {
		return nil
	}
	var out []desktopStep
	for _, item := range items {
		item = strings.TrimSpace(item)
		if !simpleTarget.MatchString(item) || complexItem.MatchString(item) {
			return nil
		}
		steps, flex := oneCommand("open " + item)
		if flex || len(steps) != 1 || steps[0].ID == "unsupported" {
			return nil
		}
		out = append(out, steps[0])
	}
	return out
}
