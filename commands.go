package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	powerRequest   = regexp.MustCompile("(?i)^(?:(?:can|could|would|will) you |i want you to )?(?:please )?(?:(?:shut ?down|power off|turn off)(?: (?:my |the |this )?(?:pc|computer|laptop))?|(?:shut|turn|power) (?:my |the |this )?(?:pc|computer|laptop) (?:down|off)|išjunk (?:mano )?kompiuterį)(?: now)?(?: please)?[.!?]*$")
	programRequest = regexp.MustCompile("(?i)^(?:(?:can|could|would|will) you |i want you to )?(?:please )?(?:open|launch|start|run|paleisk|atidaryk) (?:my |the )?([\\pL\\pN][\\pL\\pN +()_-]{0,68})[.!?]*$")
	draftStart     = regexp.MustCompile("(?i)^(?:(?:can|could|would|will) you |i (?:want|need) you to )?(?:please )?(?:write|draft|compose|create|make|generate|save|put|open|launch|start|take|type|parašyk|sukurk|atidaryk)\\b")
	draftVerb      = regexp.MustCompile("(?i)\\b(?:write|draft|compose|create|make|generate|save|put|type|parašyk|sukurk)\\b")
	noteTarget     = regexp.MustCompile("(?i)\\b(?:note ?pad|notes? app|text editor|text document|text file|užrašinę|užrašinėje)(?:\\s|$|[.,?!])")
	deskTarget     = regexp.MustCompile("(?i)\\b(?:on|onto|to|in) (?:my |the |this |your )?desktop\\b|\\bdesktop (?:file|note)\\b|darbalaukyje")
	outputType     = regexp.MustCompile("(?i)\\b(?:file|text|quote|code|script|poem|list|note|document|letter|story|essay|draft|summary|checklist|report|python|html)\\b|\\.txt\\b")
	avoidWrite     = regexp.MustCompile("(?i)\\b(?:do not|don['’]t|never|avoid|instead of) (?:open|launch|save|write|create|use|make)\\b")
	fence          = regexp.MustCompile("(?s)" + strings.Repeat(string(rune(96)), 3) + "[^\\n]*\\n(.*?)\\n" + strings.Repeat(string(rune(96)), 3))
)

func wantsDraft(t task) bool {
	p := strings.ToLower(strings.Join(strings.Fields(t.Prompt), " "))
	return t.Agent && draftStart.MatchString(p) && draftVerb.MatchString(p) && !avoidWrite.MatchString(p) && (noteTarget.MatchString(p) || deskTarget.MatchString(p) && outputType.MatchString(p))
}
func draftStep(prompt, body string) desktopStep {
	body = strings.TrimSpace(body)
	if m := fence.FindAllStringSubmatch(body, -1); len(m) == 1 && (m[0][0] == body || regexp.MustCompile("(?i)\\b(code|script|python|program|javascript|html)\\b").MatchString(prompt)) {
		body = m[0][1]
	}
	desktop := deskTarget.MatchString(strings.Join(strings.Fields(prompt), " "))
	folder := "Echo workspace"
	if desktop {
		folder = "Desktop"
	}
	name := fmt.Sprintf("Echo %s %04d.txt", time.Now().Format("2006-01-02 150405"), time.Now().Nanosecond()%10000)
	return desktopStep{ID: "draft", Label: folder + " / " + name + " · Notepad", Draft: body, Desktop: desktop, Name: name}
}

func namedLink(file, name string) bool {
	if strings.EqualFold(file, name+".lnk") {
		return true
	}
	return strings.EqualFold(filepath.Ext(file), ".lnk") && appName.MatchString(name) && appKey(strings.TrimSuffix(file, filepath.Ext(file))) == appKey(name)
}
func matchShortcut(ctx context.Context, roots []string, name string) (string, error) {
	var found string
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil || d.IsDir() || !d.Type().IsRegular() || !namedLink(d.Name(), name) {
				return nil
			}
			if found != "" {
				return nil
			}
			found = path
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	if found == "" {
		return "", errors.New("No exact Start menu shortcut found. Try the app name shown in Start.")
	}
	return found, nil
}
