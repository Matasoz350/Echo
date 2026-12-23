package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type installedApp struct{ Name, AppID string }

var shellID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{1,160}$`)
var packageID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*_[A-Za-z0-9]+![A-Za-z0-9._-]+$`)
var appleID = regexp.MustCompile(`(?i)^AppleInc\.AppleMusic(?:Win)?_[a-z0-9]+![a-z0-9._-]+$`)

func appKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
func packagedApp(apps []installedApp, name string) (string, error) {
	key := appKey(name)
	id := ""
	for _, a := range apps {
		if !packageID.MatchString(a.AppID) || key == "" {
			continue
		}
		if key == "applemusic" {
			if !appleID.MatchString(a.AppID) {
				continue
			}
		} else if appKey(a.Name) != key {
			continue
		}
		if id != "" && !strings.EqualFold(id, a.AppID) {
			return "", errors.New("Several installed apps match. Choose the app in Windows Start.")
		}
		id = a.AppID
	}
	if id == "" {
		return "", errors.New("No matching packaged app was found. Ask Echo to list installed apps or check the name in Windows Start.")
	}
	return id, nil
}

type shellRequest struct{ op, path, filter string }

var appList = regexp.MustCompile(`(?i)^(?:list|show|show me) (?:all )?(?:my )?(?:installed |start menu )?(?:apps|applications|programs)$`)
var folders = regexp.MustCompile(`(?i)^(list|show|open folder|read|summarize) (?:me )?(?:the )?(?:files (?:in|on) |contents of |file )?(?:my )?((?:desktop|downloads|documents|pictures|music|videos)(?:[\\/].+| folder)?|[a-z]:[\\/].*?)$`)
var findFiles = regexp.MustCompile(`(?i)^(?:search for|find) (?:files? (?:named |matching )?)?(.{1,100}) (?:in|on) (?:my )?((?:desktop|downloads|documents|pictures|music|videos)(?:[\\/].+| folder)?|[a-z]:[\\/].*?)$`)

var namedFile = regexp.MustCompile(`(?i)^(read|summarize) (?:the )?(?:file )?([^\\/:*?"<>|]+\.(?:txt|csv|json|md|log)) (?:in|on|from) (?:my )?(desktop|downloads|documents|pictures|music|videos)(?: folder)?$`)

func parseShell(prompt string) (shellRequest, bool) {
	p := prefixRequest.ReplaceAllString(strings.TrimRight(strings.TrimSpace(prompt), ".!?"), "")
	if m := namedFile.FindStringSubmatch(p); m != nil {
		return shellRequest{op: strings.ToLower(m[1]), path: m[3] + "/" + m[2]}, true
	}
	if appList.MatchString(p) {
		return shellRequest{op: "apps"}, true
	}
	if m := folders.FindStringSubmatch(p); m != nil {
		return shellRequest{op: strings.ToLower(m[1]), path: m[2]}, true
	}
	if m := findFiles.FindStringSubmatch(p); m != nil {
		return shellRequest{"find", m[2], strings.ToLower(m[1])}, true
	}
	return shellRequest{}, false
}

var privatePath = regexp.MustCompile(`(?i)(?:^|[\\/])(?:\.|windows(?:[\\/]|$)|appdata(?:[\\/]|$)|programdata(?:[\\/]|$)|\$)|password|credentials?|secret|token|private[_ -]?key|wallet|cookies|login data|id_rsa`)

// Never feed a path, model output or transcript into a command interpreter.
// The Windows adapter resolves the known folder, then asks about this exact target.
func fileResult(ctx context.Context, q shellRequest, path string, approve func(string) error, open func(string) error) (string, error) {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) || privatePath.MatchString(path) || strings.HasPrefix(path, `\\`) || strings.ContainsAny(strings.TrimPrefix(path, filepath.VolumeName(path)), ":*?\"<>|\r\n") {
		return "", errors.New("Choose a local, non-sensitive folder or text file.")
	}
	actual, err := filepath.EvalSymlinks(path)
	if err != nil || !strings.EqualFold(actual, path) {
		return "", errors.New("Path unavailable. Use the full local path without links.")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	reading := q.op == "read" || q.op == "summarize"
	if reading {
		if !info.Mode().IsRegular() || !strings.Contains(" .txt .md .csv .log .json ", " "+strings.ToLower(filepath.Ext(path))+" ") || filepath.Ext(path) == "" || info.Size() > 32<<10 {
			return "", errors.New("Choose a UTF-8 text file (.txt, .md, .csv, .log, .json) up to 32 KiB.")
		}
	} else if !info.IsDir() {
		return "", errors.New("Choose a folder for this action.")
	}
	if err := approve("Allow Echo to " + q.op + " this location once?\n\n" + path + "\n\nResults can appear in local chat history and be spoken aloud."); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if q.op == "open folder" {
		return "Requested File Explorer for " + path, open(path)
	}
	if reading {
		f, e := os.Open(path)
		if e != nil {
			return "", e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, (32<<10)+1))
		if e != nil || len(b) > 32<<10 || !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 || sensitive(string(b)) {
			return "", errors.New("This file is too large, unreadable or may contain private information.")
		}
		if len(b) == 0 {
			return "", errors.New("This file is empty.")
		}
		return string(b), nil
	}
	root, e := os.OpenRoot(path)
	if e != nil {
		return "", e
	}
	defer root.Close()
	var results []string
	count, skipped := 0, 0
	// Read directories incrementally so very large folders stay cancellable.
	var visit func(string, int) error
	visit = func(dir string, depth int) error {
		f, e := root.Open(dir)
		if e != nil {
			return e
		}
		defer f.Close()
		for count < 8000 && len(results) < 80 {
			entries, e := f.ReadDir(64)
			for _, item := range entries {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if count >= 8000 || len(results) >= 80 {
					return nil
				}
				count++
				rel := filepath.Join(dir, item.Name())
				if item.Type()&fs.ModeSymlink != 0 || privatePath.MatchString(rel) {
					continue
				}
				if strings.Contains(strings.ToLower(item.Name()), q.filter) {
					label := rel
					if item.IsDir() {
						label += string(filepath.Separator)
					}
					results = append(results, label)
				}
				if q.op == "find" && item.IsDir() && depth < 6 {
					if err := visit(rel, depth+1); err != nil {
						skipped++
					}
				}
			}
			if e == io.EOF {
				return nil
			}
			if e != nil {
				return e
			}
		}
		return nil
	}
	if err := visit(".", 0); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	sort.Strings(results)
	status := fmt.Sprintf("%d results in %s", len(results), path)
	if count >= 8000 || len(results) >= 80 || skipped > 0 {
		status += " (partial)"
	}
	return strings.Join(append([]string{status}, results...), "\n"), nil
}

func desktopRequest(prompt string) bool {
	if _, ok := parseShell(prompt); ok {
		return true
	}
	p := prefixRequest.ReplaceAllString(strings.ToLower(strings.TrimSpace(prompt)), "")
	if musicFlow.MatchString(p) {
		return true
	}
	if strings.HasPrefix(p, "open ") || strings.HasPrefix(p, "launch ") || strings.HasPrefix(p, "start ") {
		steps, _ := sequence(prompt)
		return len(steps) > 0 && steps[0].ID != "unsupported"
	}
	return false
}

// Permit a shortened display name only when there is one unique candidate
// and Windows will show the full resolved name for confirmation.
func resolveAppName(apps []installedApp, requested string) string {
	key := appKey(requested)
	if len(key) < 3 || key == "nordpass" {
		return requested
	}
	var name string
	ambiguous := false
	for _, a := range apps {
		k := appKey(a.Name)
		if k == key {
			return a.Name
		}
		if !strings.HasPrefix(k, key) || !validApp(a.Name) {
			continue
		}
		if name != "" && name != a.Name {
			ambiguous = true
		}
		name = a.Name
	}
	if ambiguous || name == "" {
		return requested
	}
	return name
}
