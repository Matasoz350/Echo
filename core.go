package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const cloudModel = "gpt-oss:120b-cloud"

// One explicit question, independent of all local chat and tool context.
func cloudQuestion(ctx context.Context, t task, send func(event)) error {
	p := strings.TrimSpace(t.Prompt)
	if t.Agent || t.Screen != nil || t.AutoRemember || t.Web || p == "" || len(p) > 16000 || sensitive(p) {
		return errors.New("Cloud accepts a single non-sensitive text question with tools off.")
	}
	send(event{Kind: "phase", Text: "Asking Ollama Cloud"})
	data := map[string]any{"model": cloudModel, "stream": true, "messages": []message{{Role: "user", Content: p}}}
	first := true
	err := chatResponse(ctx, data, func(e event) {
		if first && e.Kind == "token" && e.Text != "" {
			first = false
			e.Text = "Ollama Cloud · GPT-OSS 120B\n\n" + e.Text
		}
		send(e)
	}, 2*time.Minute)
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("Check Ollama sign-in and run ollama pull %s if needed. %w", cloudModel, err)
	}
	return err
}

var weatherQuery = regexp.MustCompile(`(?i)^(?:(?:what['’]s|what is|how['’]s|how is|tell me|show me|check|what will|what will be) (?:the )?)?(?:(today|tomorrow)(?:['’]s)? )?(?:weather|forecast|weather forecast|temperature)(?: be| like)?(?: (today|tomorrow))?(?: (?:in |for |at )?([\pL][\pL .’'-]{0,62}?))?(?: (today|tomorrow|right now|now))?[.?!]*$`)

func weatherLocation(prompt, city string) (string, bool, bool) {
	m := weatherQuery.FindStringSubmatch(strings.TrimSpace(prompt))
	if m == nil {
		return "", false, false
	}
	name := strings.TrimSpace(m[3])
	switch strings.ToLower(name) {
	case "", "here", "today", "tomorrow", "now", "right now", "outside", "near me":
		name = strings.TrimSpace(city)
	}
	return name, strings.Contains(strings.ToLower(prompt), "tomorrow"), true
}
func weatherData(ctx context.Context, address string, result any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return err
	}
	resp, err := webClient.Do(req)
	if err != nil {
		return errors.New("Cannot reach Open-Meteo. Try again later.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(result) != nil {
		return errors.New("Open-Meteo returned no usable weather data.")
	}
	return nil
}
func weatherReport(ctx context.Context, city string, tomorrow bool) (string, error) {
	if city == "" || len(city) > 180 || sensitive(city) {
		return "", errors.New("Include a city, or set your weather city in Echo Core.")
	}
	var geo struct {
		Results []struct {
			Name, Country       string
			Latitude, Longitude *float64
		}
	}
	if err := weatherData(ctx, "https://geocoding-api.open-meteo.com/v1/search?count=1&name="+url.QueryEscape(city), &geo); err != nil {
		return "", err
	}
	if len(geo.Results) == 0 || geo.Results[0].Latitude == nil || geo.Results[0].Longitude == nil {
		return "", errors.New("City not found. Try a nearby town.")
	}
	place := geo.Results[0]
	var forecast struct {
		Current struct {
			Temp *float64 `json:"temperature_2m"`
			Wind *float64 `json:"wind_speed_10m"`
		}
		Daily struct {
			High []*float64 `json:"temperature_2m_max"`
			Low  []*float64 `json:"temperature_2m_min"`
			Rain []*float64 `json:"precipitation_probability_max"`
			Time []string
		}
	}
	address := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%f&longitude=%f&timezone=auto&forecast_days=2&current=temperature_2m,wind_speed_10m&daily=temperature_2m_max,temperature_2m_min,precipitation_probability_max", *place.Latitude, *place.Longitude)
	if err := weatherData(ctx, address, &forecast); err != nil {
		return "", err
	}
	d, c := forecast.Daily, forecast.Current
	i := 0
	label := "Today"
	if tomorrow {
		i = 1
		label = "Tomorrow"
	}
	if len(d.Time) <= i || len(d.Low) <= i || len(d.High) <= i || len(d.Rain) <= i || d.Low[i] == nil || d.High[i] == nil || d.Rain[i] == nil {
		return "", errors.New("Forecast incomplete. Try a different city.")
	}
	result := place.Name + ", " + place.Country + "\n"
	if !tomorrow && c.Temp != nil && c.Wind != nil {
		result += fmt.Sprintf("Now %.1f°C, wind %.0f km/h. ", *c.Temp, *c.Wind)
	}
	return result + fmt.Sprintf("%s (%s) · %.0f to %.0f°C, up to %.0f%% chance of precipitation.", label, d.Time[i], *d.Low[i], *d.High[i], *d.Rain[i]), nil
}
