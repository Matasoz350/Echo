package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	libraryPath    = regexp.MustCompile(`(?i)"path"\s+"([^"]+)"`)
	gameTitle      = regexp.MustCompile(`(?i)"name"\s+"([^"]+)"`)
	gameFile       = regexp.MustCompile(`(?i)^appmanifest_([0-9]+)\.acf$`)
	standaloneGame = regexp.MustCompile(`(?i)^(?:open|run|start|launch|play|let's play|i want to play) (?:the game )?(.+?)(?: (?:on|via|in|through) steam)?$`)
	steamSuffix    = regexp.MustCompile(`(?i) (?:on|via|in|through) steam$`)
	errGameMissing = errors.New("Steam did not list that game. Check its installed title and whether the library drive is connected.")
)

func knownGame(name string) string {
	switch {
	case sameGame("ROB RUN", name):
		return "4262460"
	case sameGame("Counter-Strike 2", name):
		return "730"
	}
	return ""
}

func gameStep(name, profile string) desktopStep {
	return desktopStep{ID: "game", Name: name, Profile: profile, Label: "Steam game · " + name}
}

// Resolve across all local libraries, including secondary drives. A missing
// registry value or inaccessible drive doesn't invalidate a known Steam ID.
func resolveGame(ctx context.Context, roots []string, name string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if id := knownGame(name); id != "" {
		return id, nil
	}
	libraries := map[string]bool{}
	for _, root := range roots {
		if !filepath.IsAbs(root) || strings.HasPrefix(root, `\\`) {
			continue
		}
		libraries[filepath.Clean(root)] = true
		for _, dir := range []string{"steamapps", "config"} {
			data, _ := os.ReadFile(filepath.Join(root, dir, "libraryfolders.vdf"))
			for _, m := range libraryPath.FindAllStringSubmatch(string(data), -1) {
				path := strings.ReplaceAll(m[1], `\\`, `\`)
				if filepath.IsAbs(path) && !strings.HasPrefix(path, `\\`) {
					libraries[filepath.Clean(path)] = true
				}
			}
		}
	}
	id := ""
	for library := range libraries {
		dir := filepath.Join(library, "steamapps")
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			match := gameFile.FindStringSubmatch(entry.Name())
			if match == nil || !entry.Type().IsRegular() {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			title := gameTitle.FindStringSubmatch(string(raw))
			if title != nil && sameGame(title[1], name) {
				if id != "" && id != match[1] {
					return "", errors.New("Multiple installed Steam games have that title. Open the intended game from Steam Library.")
				}
				id = match[1]
			}
		}
	}
	if id == "" {
		return "", errGameMissing
	}
	return id, nil
}
