package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestCloudScope(t *testing.T) {
	turn := testTurn("Describe a spiral galaxy")
	turn.Cloud = true
	turn.City = "private"
	calls := 0
	mockHTTP(t, &local, func(req *http.Request) string {
		calls++
		var body struct {
			Model    string
			Messages []message
		}
		if req.URL.Host != "127.0.0.1:11434" || req.URL.Path != "/api/chat" || json.NewDecoder(req.Body).Decode(&body) != nil || body.Model != cloudModel || len(body.Messages) != 1 || body.Messages[0].Role != "user" || body.Messages[0].Content != turn.Prompt {
			t.Fatal("unexpected cloud payload", body)
		}
		return `{"message":{"content":"A galaxy"},"done":true}`
	})
	s := storage{}
	ask := func() error { return s.run(context.Background(), "chat", turn, func(event) {}) }
	if err := ask(); err != nil {
		t.Fatal(err)
	}
	turn.Agent = true
	if ask() == nil {
		t.Fatal("cloud tool access")
	}
	turn.Agent = false
	turn.Screen = &windowRef{}
	if ask() == nil {
		t.Fatal("screen access")
	}
	turn.Screen = nil
	turn.Prompt = "My password is secret"
	if ask() == nil || calls != 1 {
		t.Fatal("sensitive question or repeated call")
	}
}
func TestWeatherLookup(t *testing.T) {
	for q, city := range map[string]string{"What's the weather in New York tomorrow?": "New York", "weather": "Rome", "weather tomorrow": "Rome", "Show me the forecast for São Paulo": "São Paulo", "What is the weather like in Dublin today?": "Dublin", "What will the weather be in Paris tomorrow?": "Paris"} {
		if c, _, ok := weatherLocation(q, "Rome"); !ok || city != c {
			t.Error(q, c)
		}
	}
	turn := testTurn("weather tomorrow")
	turn.City = "Rome"
	turn.Web = true
	mockHTTP(t, &webClient, func(req *http.Request) string {
		if strings.Contains(req.URL.String(), "private") {
			t.Fatal("extra context")
		}
		switch req.URL.Host {
		case "geocoding-api.open-meteo.com":
			if req.URL.Query().Get("name") != "Rome" {
				t.Fatal(req.URL)
			}
			return `{"results":[{"name":"Rome","country":"Italy","latitude":1,"longitude":2}]}`
		case "api.open-meteo.com":
			return `{"current":{"temperature_2m":8,"wind_speed_10m":14},"daily":{"time":["Monday","Tuesday"],"temperature_2m_min":[5,6],"temperature_2m_max":[20,25],"precipitation_probability_max":[10,30]}}`
		default:
			t.Fatal(req.URL)
			return ""
		}
	})
	var answer string
	var sources []sourceLink
	s := storage{}
	handled, err := s.assist(context.Background(), turn, func(e event) {
		if e.Kind == "token" {
			answer += e.Text
		}
		if e.Kind == "sources" {
			sources = e.Sources
		}
	})
	if !handled || err != nil || !strings.Contains(answer, "6 to 25°C") || len(sources) != 1 {
		t.Fatal(err, answer, sources)
	}
}
func TestAppWindowReceipts(t *testing.T) {
	for _, found := range []bool{false, true} {
		d := desktopTools{execute: func(context.Context, desktopStep) error { return nil }, visible: func(ctx context.Context, name string) bool { return found && name == "notepad" }}
		d.enabled.Store(true)
		var last event
		err := d.perform(context.Background(), []desktopStep{{ID: "notepad", Label: "Notepad"}}, func(e event) { last = e })
		if err != nil || last.Kind != "action" || last.Verified != found {
			t.Fatal(err, last)
		}
	}
}

func TestNewsTimeFilter(t *testing.T) {
	mockHTTP(t, &webClient, func(req *http.Request) string {
		q := req.URL.Query()
		if q.Get("kp") != "1" || (q.Get("df") == "d") != (q.Get("q") == "latest space news") {
			t.Fatal(req.URL)
		}
		return "<p>No results</p>"
	})
	for _, q := range []string{"latest space news", "What is a star?"} {
		_, _ = webSearch(context.Background(), q)
	}
}
