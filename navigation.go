package main

import (
	"net/url"
	"regexp"
	"strings"
)

// Bind a site and its destination before splitting unrelated desktop actions.
// Unknown paths use a visible search, never a hostname guessed from prose.
var (
	newDestination = regexp.MustCompile(`(?i)(?:, *| (?:and then|then|and) )(?:go to|navigate to) ([^ ,/]+)`)
	browserLead    = regexp.MustCompile(`(?i)^(?:open|launch|start) (?:my |the )?(?:web browser|browser|chrome|google chrome|edge|firefox)[ ,]+(?:(?:and then|then|and) )?(go to|visit|navigate to|open) `)
	navStart       = regexp.MustCompile(`(?i)^(?:open|visit|go to|navigate to|take me to|bring up|launch|start) (?:the )?([^ ,/]+)(.*)$`)
	navTail        = regexp.MustCompile(`(?i)^[ ,]+(?:(?:and then|then|and) )?(go to|navigate to|visit|open|find|look up|search(?: for)?|show me) (.+)$`)
	channelOn      = regexp.MustCompile(`(?i)^(?:open|visit|go to|find|show me|take me to) (.+?) on ([a-z.]+)$`)
	channelWord    = regexp.MustCompile(`(?i)^(?:the )?(?:channel|profile|stream|user|page|subreddit)(?: of| named)? |(?:['’]s|['’])? (?:channel|profile|stream|page|subreddit)$`)
	handlePattern  = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,62}$`)
	siteNames      = map[string]string{
		"twitch": "www.twitch.tv", "twich": "www.twitch.tv", "twtich": "www.twitch.tv", "twitch.tv": "www.twitch.tv",
		"youtube": "www.youtube.com", "yt": "www.youtube.com", "reddit": "www.reddit.com", "instagram": "www.instagram.com",
		"tiktok": "www.tiktok.com", "github": "github.com", "wikipedia": "www.wikipedia.org", "google": "www.google.com",
		"x": "x.com", "twitter": "x.com", "spotify": "open.spotify.com", "facebook": "www.facebook.com",
	}
)

func siteHost(raw string) string {
	raw = strings.TrimPrefix(strings.ToLower(raw), "www.")
	for _, domain := range siteNames {
		if strings.TrimPrefix(domain, "www.") == raw {
			return domain
		}
	}
	if host := siteNames[raw]; host != "" {
		return host
	}
	if publicLink("https://"+raw+"/") && !strings.ContainsAny(raw, "/?#:@") && !strings.HasSuffix(raw, ".exe") {
		return raw
	}
	return ""
}
func webStep(dest string) []desktopStep {
	if !publicLink(dest) {
		return []desktopStep{{ID: "unsupported", Label: "Invalid website"}}
	}
	return []desktopStep{{ID: "site", URL: dest, Label: dest}}
}
func navigation(p string) []desktopStep {
	var host, target string
	search := false
	if m := channelOn.FindStringSubmatch(p); m != nil && siteHost(m[2]) != "" {
		host, target = siteHost(m[2]), m[1]
	} else if m := navStart.FindStringSubmatch(p); m != nil {
		host = siteHost(m[1])
		tail := navTail.FindStringSubmatch(m[2])
		if host == "" {
			if tail != nil && !sensitive(p) && channelWord.MatchString(tail[2]) {
				return webStep("https://duckduckgo.com/?kp=1&q=" + url.QueryEscape(m[1]+" "+tail[2]))
			}
			return nil
		}
		if m[2] == "" {
			if host == "github.com" {
				return []desktopStep{{ID: "github", Label: "GitHub", URL: "https://github.com/"}}
			}
			return webStep("https://" + host + "/")
		}
		if tail != nil {
			target = tail[2]
			search = strings.HasPrefix(strings.ToLower(tail[1]), "search") || strings.EqualFold(tail[1], "look up")
		} else if channelWord.MatchString(strings.TrimSpace(m[2])) || strings.HasPrefix(m[2], " @") {
			target = strings.TrimSpace(m[2])
		} else {
			return nil
		}
	} else {
		return nil
	}
	if sensitive(p) || strings.ContainsAny(target, "<>{}\\:?#&=") {
		return []desktopStep{{ID: "unsupported", Label: "Use a public name or direct HTTPS link"}}
	}
	if host == "github.com" && !search && (strings.Contains(strings.ToLower(target), "repo") || strings.Contains(target, "/")) {
		return nil
	}
	base := "https://" + host + "/"
	name := strings.TrimPrefix(strings.TrimSpace(channelWord.ReplaceAllString(target, "")), "@")
	if host == "www.reddit.com" {
		name = strings.TrimPrefix(name, "the ")
	}
	if !search && handlePattern.MatchString(name) {
		switch host {
		case "www.twitch.tv":
			name = strings.ToLower(name)
			// Common spelling variants of the public channel name.
			if !strings.Contains(target, "@") && (name == "ochnepixels" || name == "ochnepixel" || name == "ohnepixels") {
				name = "ohnepixel"
			}
			if regexp.MustCompile(`^[a-z0-9_]{1,25}$`).MatchString(name) {
				return webStep(base + name)
			}
		case "www.youtube.com", "www.tiktok.com":
			return webStep(base + "@" + name)
		case "www.reddit.com":
			return webStep(base + "r/" + name)
		case "www.instagram.com", "x.com", "www.facebook.com", "github.com":
			return webStep(base + name)
		}
	}
	q := url.QueryEscape(name)
	switch host {
	case "www.twitch.tv":
		return webStep(base + "search?term=" + q)
	case "www.youtube.com":
		return webStep(base + "results?search_query=" + q)
	case "github.com":
		return webStep(base + "search?q=" + q)
	case "www.reddit.com":
		return webStep(base + "search/?q=" + q)
	case "www.google.com":
		return webStep(base + "search?q=" + q)
	case "open.spotify.com":
		return webStep(base + "search/" + url.PathEscape(name))
	}
	return webStep("https://duckduckgo.com/?kp=1&q=" + url.QueryEscape("site:"+host+" "+name))
}
