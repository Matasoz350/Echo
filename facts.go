package main

import (
	"regexp"
	"strings"
)

// Split only user-written text, locally. Keep a shared verb on every item
// so each memory still makes sense if all the others are forgotten.
var (
	sentenceBreak  = regexp.MustCompile("[.!?]+[\\t ]+|[;\\n\\r•]+")
	bullet         = regexp.MustCompile("^(?:[-*–]|[0-9]+[.)])\\s+")
	address        = regexp.MustCompile("(?i)^(?:(?:every ?time|whenever) (?:you (?:chat|talk|speak) (?:to|with) me|we (?:chat|talk|speak))[, ]+|(?:from now on|in every chat)[, ]+)(?:please )?(?:always )?call me ")
	clause         = regexp.MustCompile("(?i)(?:,\\s*|\\s+(?:and|but|ir)\\s+)(?:(?:and|but|ir)\\s+)?((?:i |i['’]m |my |aš |mano |(?:live in|love|like|enjoy|play|speak|prefer|study|work|have|own|use|am|mėgstu|žaidžiu|gyvenu|kalbu) ))")
	joinedProfile  = regexp.MustCompile("(?i),?\\s+(?:and\\s+)?((?:i am |i['’]m |i live |my (?:name|birthday|main language) is ))")
	profileStart   = regexp.MustCompile("(?i)^(?:call me |my name is |i am \\d|i['’]m \\d)")
	verb           = regexp.MustCompile("(?i)^(?:live in|love|like|enjoy|play|speak|prefer|study|work|have|own|use|am) ")
	listLead       = regexp.MustCompile("(?i)^((?:i (?:love|like|enjoy|play|speak|study|own|use|have|prefer|collect|know|hate)|my (?:hobbies|interests|sports|languages|favou?rite [\\p{L} -]+) (?:include|are)|(?:aš )?(?:mėgstu|žaidžiu|kalbu))\\s+|(?:hobbies|interests|sports|languages|pomėgiai|sportas):\\s*)(.+)$")
	examples       = regexp.MustCompile("(?i)\\s+(?:like|such as|including)\\s+")
	bareList       = regexp.MustCompile("(?i)^[\\pL -]{1,28},\\s*[\\pL -]{1,28}(?:,\\s*| and | ir )[\\pL ,&-]+$")
	items          = regexp.MustCompile("(?i),\\s*(?:(?:and|ir)\\s+)?|\\s+(?:and|ir|&)\\s+")
	qualifier      = regexp.MustCompile("(?i)\\b(?:if|unless|when|only|not|instead|between|except|without|or|rather than|as well as|don't|don’t)\\b")
	languageReason = regexp.MustCompile("(?i)^(my (?:main |first |native )?language is .+?)\\s+so\\s+(.+)$")
)

func splitFacts(text string) []string {
	var result []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		key := factKey(s)
		if key != "" && !seen[key] {
			seen[key] = true
			result = append(result, s)
		}
	}
	for _, part := range sentenceBreak.Split(strings.TrimSpace(text), -1) {
		part = bullet.ReplaceAllString(strings.TrimSpace(part), "")
		part = strings.TrimSuffix(part, ".")
		part = address.ReplaceAllString(part, "Call me ")
		if part == "" {
			continue
		}
		if m := languageReason.FindStringSubmatch(part); m != nil {
			add(m[1])
			add(m[2])
			continue
		}
		if profileStart.MatchString(part) {
			part = joinedProfile.ReplaceAllString(part, ", $1")
		}
		start := 0
		for _, loc := range clause.FindAllStringSubmatchIndex(part, -1) {
			if qualifier.MatchString(part[start:loc[0]]) {
				break
			}
			expandList(part[start:loc[0]], add)
			start = loc[2]
		}
		expandList(part[start:], add)
	}
	if len(result) == 0 && strings.TrimSpace(text) != "" {
		return []string{strings.TrimSpace(text)}
	}
	return result
}
func factKey(s string) string {
	return strings.ToLower(strings.TrimSuffix(strings.Join(strings.Fields(s), " "), "."))
}
func expandList(s string, add func(string)) {
	s = strings.TrimSpace(s)
	if verb.MatchString(s) {
		s = "I " + s
	}
	m := listLead.FindStringSubmatch(s)
	if m == nil && bareList.MatchString(s) && !qualifier.MatchString(s) {
		for _, item := range items.Split(s, -1) {
			add(item)
		}
		return
	}
	if m == nil || qualifier.MatchString(s) {
		add(s)
		return
	}
	prefix, body := m[1], m[2]
	if strings.ContainsAny(body, "0123456789") && !strings.Contains(body, ", ") && strings.Contains(body, ",") {
		add(s)
		return
	}
	if loc := examples.FindStringIndex(body); loc != nil {
		add(prefix + body[:loc[0]])
		body = body[loc[1]:]
	}
	switch strings.ToLower(strings.TrimSpace(prefix)) {
	case "my hobbies are", "my hobbies include", "hobbies:":
		prefix = "Hobby: "
	case "my interests are", "my interests include", "interests:":
		prefix = "Interest: "
	case "my sports are", "my sports include", "sports:":
		prefix = "Sport: "
	case "my languages are", "my languages include", "languages:":
		prefix = "Language: "
	}
	for _, item := range items.Split(body, -1) {
		if strings.TrimSpace(item) != "" {
			add(prefix + item)
		}
	}
}
