package main

import (
	"context"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"strings"
	"testing"
)

func testFrame(level byte) screenFrame {
	p := image.NewRGBA(image.Rect(0, 0, 180, 120))
	for i := range p.Pix {
		p.Pix[i] = level
	}
	return screenFrame{p, 360, 240}
}
func TestVisionTurn(t *testing.T) {
	for _, mode := range []string{"interrupted", "allow", "view", "reject", "changed", "text model", "cloud", "bad text", "unchanged", "replan"} {
		t.Run(mode, func(t *testing.T) {
			turn := testTurn("Click the blue tab")
			turn.Agent = mode != "view"
			turn.Screen = &windowRef{App: "Example", Title: "private window title"}
			turn.Web = true
			turn.AutoRemember = true
			captures, clicks, queries, reviews := 0, 0, 0, 0
			st := &screenTools{
				capture: func(ctx context.Context, w windowRef) (screenFrame, error) {
					captures++
					if mode == "replan" && captures >= 2 {
						if clicks > 0 {
							return testFrame(100), nil
						}
						return testFrame(248), nil
					}
					if (captures == 2 && mode == "changed") || (clicks > 0 && mode != "unchanged") {
						return testFrame(248), nil
					}
					return testFrame(2), nil
				},
				aim: func(ctx context.Context, w windowRef, x, y int) error {
					if mode == "interrupted" {
						return context.Canceled
					}
					return nil
				},
				click: func(ctx context.Context, w windowRef, x, y, width, height int) error {
					if x != 90 || y != 120 || width != 360 || height != 240 {
						t.Fatal(x, y, width, height)
					}
					clicks++
					return nil
				},
			}
			d := &desktopTools{screen: st}
			d.enabled.Store(true)
			mockHTTP(t, &local, func(req *http.Request) string {
				switch req.URL.Path {
				case "/api/tags":
					return `{"models":[{"name":"gemma4:e4b"}]}`
				case "/api/show":
					if mode == "text model" {
						return `{"capabilities":["completion"]}`
					}
					if mode == "cloud" {
						return `{"capabilities":["vision"],"remote_host":"other"}`
					}
					return `{"capabilities":["completion","vision"]}`
				case "/api/chat":
					queries++
					body, _ := io.ReadAll(req.Body)
					if !strings.Contains(string(body), `"images":["/9j/`) || strings.Contains(string(body), "private window title") || strings.Contains(string(body), "private attachment") || strings.Contains(string(body), "old private reply") {
						t.Fatal("incorrect image context")
					}
					answer := `{"action":"click","target":"blue tab","x":400,"y":500}`
					if mode == "bad text" {
						answer = `{"action":"type","target":"Search","text":"invented"}`
					}
					if queries > 1 && (mode != "replan" || queries > 2) {
						answer = `{"action":"done","observation":"Blue tab visible"}`
					}
					out, _ := json.Marshal(map[string]any{"message": message{Content: answer}})
					return string(out)
				default:
					t.Fatal(req.URL)
					return ""
				}
			})
			err := runTask(context.Background(), "chat", turn, &storage{desktop: d}, func(e event) {
				if e.Review != nil {
					reviews++
					if !turn.Agent || !st.gate.resolve(e.Review.ID, mode != "reject", 250, 500) || st.gate.resolve(e.Review.ID, true, 0, 0) {
						t.Fatal("review protocol")
					}
				}
			})
			switch mode {
			case "replan":
				if err != nil || clicks != 1 || queries != 3 || reviews != 2 {
					t.Fatal(err, clicks, queries, reviews)
				}
			case "allow":
				if err != nil || clicks != 1 || queries != 2 || reviews != 1 {
					t.Fatal(err, clicks, queries, reviews)
				}
			case "view":
				if err != nil || clicks != 0 || queries != 1 || reviews != 0 {
					t.Fatal(err, clicks, queries, reviews)
				}
			case "unchanged":
				if err == nil || clicks != 1 || queries != 1 {
					t.Fatal(err, clicks, queries)
				}
			case "cloud", "text model":
				if err == nil || captures != 0 || queries != 0 {
					t.Fatal(err, captures, queries)
				}
			default:
				if err == nil || clicks != 0 {
					t.Fatal(err, clicks)
				}
			}
		})
	}
}
