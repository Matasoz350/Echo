package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSiteCommands(t *testing.T) {
	for query, want := range map[string]string{
		"go to twich": "https://www.twitch.tv/",
		"open twich and go to ochnepixels channel":                        "https://www.twitch.tv/ohnepixel",
		"open my browser then go to twitch and go to Example_2's channel": "https://www.twitch.tv/example_2",
		"open twitch then open @Example_2":                                "https://www.twitch.tv/example_2",
		"go to @Alpha on Twitch":                                          "https://www.twitch.tv/alpha",
		"can you open Twitch and go to the channel NamedExample":          "https://www.twitch.tv/namedexample",
		"please open YouTube and go to @Example":                          "https://www.youtube.com/@Example",
		"open youtube and search for piano lessons":                       "https://www.youtube.com/results?search_query=piano+lessons",
		"open twitch and find two words":                                  "https://www.twitch.tv/search?term=two+words",
		"open reddit and visit the climbing subreddit":                    "https://www.reddit.com/r/climbing",
		"visit github and go to Example/Repo":                             "https://github.com/Example/Repo",
		"open example.org and search for guitar":                          "https://duckduckgo.com/?kp=1&q=site%3Aexample.org+guitar",
		"open Instagram and visit example's profile":                      "https://www.instagram.com/example",
	} {
		steps, _ := sequence(query)
		if len(steps) != 1 || steps[0].URL != want || !publicLink(steps[0].URL) {
			t.Errorf("%s got %+v", query, steps)
		}
	}
}
func TestSiteChains(t *testing.T) {
	for _, q := range []string{"open Calculator and go to twich and go to Charlie channel then open Paint", "open Calculator then open Twitch and go to Alice's channel then open Paint", "open Calculator then visit youtube and find @Alice then open Paint"} {
		s, _ := sequence(q)
		if len(s) != 3 || s[0].ID != "calculator" || s[1].ID != "site" || s[2].ID != "paint" {
			t.Error(q, s)
		}
	}
	for _, q := range []string{"do not open Twitch", "open twitch and find my password", "go to twitch and search for api key"} {
		s, _ := sequence(q)
		for _, v := range s {
			if v.URL != "" {
				t.Error(q, s)
			}
		}
	}
}
func TestSteamIdentity(t *testing.T) {
	fixture := `"users"
{
 "76561197960265729"
 {
 "PersonaName" "Example"
 }
 "76561197960265730"
 {
 "PersonaName" "Other"
 }
}`
	if !matchesPersona(strings.NewReader(fixture), "EXAMPLE", 1) || matchesPersona(strings.NewReader(fixture), "Example", 2) || matchesPersona(strings.NewReader(strings.ReplaceAll(fixture, "Other", "Example")), "Example", 1) {
		t.Fatal("identity mismatch")
	}
	s, _ := sequence("open steam, select my Example account and launch Robrun")
	if len(s) != 3 || s[2].Profile != "Example" || !sameGame("ROB RUN", s[2].Name) {
		t.Error(s)
	}
}
func TestWaitForSteam(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	i := 0
	err := waitForProfile(ctx, time.Millisecond, func() bool { i++; return i != 2 })
	if err != nil || i != 4 {
		t.Fatal(err, i)
	}
	cancel()
	if waitForProfile(ctx, time.Millisecond, func() bool { return true }) == nil {
		t.Fatal("ignored stop")
	}
}

func TestProfileFailureStopsGame(t *testing.T) {
	var attempted []string
	d := desktopTools{execute: func(ctx context.Context, s desktopStep) error {
		attempted = append(attempted, s.ID)
		if s.ID == "account" {
			return context.DeadlineExceeded
		}
		return nil
	}}
	d.enabled.Store(true)
	steps, _ := sequence("open steam select Example account and launch Example Game")
	if d.perform(context.Background(), steps, func(event) {}) == nil || strings.Join(attempted, ",") != "steam,account" {
		t.Fatal(attempted)
	}
}
