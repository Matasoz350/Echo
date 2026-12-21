package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

func TestMicrophoneChoice(t *testing.T) {
	devices := []microphone{{"usb", "Input", false, 0}, {"internal", "Input", true, 1}}
	labelMicrophones(devices)
	if devices[0].Name == devices[1].Name {
		t.Fatal("duplicate device names")
	}
	if d, err := selectMicrophone(devices, ""); err != nil || d.ID != "internal" {
		t.Fatal(d, err)
	}
	devices[0], devices[1] = devices[1], devices[0]
	if d, err := selectMicrophone(devices, "usb"); err != nil || d.ID != "usb" {
		t.Fatal(d, err)
	}
	if _, err := selectMicrophone(devices[:1], "usb"); err == nil {
		t.Fatal("silent device substitution")
	}
}

func TestMicrophoneGain(t *testing.T) {
	data := []int16{0, 8000, -8192}
	if level := amplify(data, 200); level != 50 || data[1] != 16000 || data[2] != -16384 {
		t.Fatal(data, level)
	}
	if level := amplify(data, 400); level != 100 || data[1] != 32767 || data[2] != -32768 {
		t.Fatal(data, level)
	}
	if level := amplify(data[:1], 300); level != 0 {
		t.Fatal(level)
	}
}

func TestLastModelSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "echo.db")
	db, err := database(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := setupStorage(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.rememberModel("group/second:8b"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = database(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s, err = setupStorage(db, "")
	if err != nil || s.lastModel() != "group/second:8b" {
		t.Fatal(err, s.lastModel())
	}
	mockHTTP(t, &local, func(r *http.Request) string { return `{"models":[{"name":"first:1b"},{"name":"group/second:8b"}]}` })
	if err := s.scan(context.Background(), func(e event) {
		if e.Text != "" || len(e.Models) != 2 {
			t.Fatal(e)
		}
	}); err != nil {
		t.Fatal(err)
	}
}
func TestVoiceKeepAlive(t *testing.T) {
	turn := testTurn("Hello")
	turn.Spoken = true
	checked := false
	mockHTTP(t, &local, func(r *http.Request) string {
		if r.URL.Path == "/api/tags" {
			return `{"models":[{"name":"gemma4:e4b"}]}`
		}
		var body struct {
			Keep string `json:"keep_alive"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Keep != "15m" {
			t.Fatal(err, body)
		}
		checked = true
		return `{"message":{"content":"Hello"},"done":true}`
	})
	if err := runTask(context.Background(), "chat", turn, nil, func(event) {}); err != nil || !checked {
		t.Fatal(err)
	}
}
