package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func notes(db *sql.DB) ([]string, error) {
	rows, err := db.Query("SELECT note FROM memories ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func remember(db *sql.DB, s string) error {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > 240 {
		return errors.New("Use 1 to 240 characters per note.")
	}
	result, err := db.Exec("INSERT OR IGNORE INTO memories(note) SELECT ? WHERE (SELECT COUNT(*) FROM memories)<12", s)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return errors.New("Already saved or all 12 slots are full.")
	}
	return nil
}

// One plain filename. No model-supplied path, executable suffix or replacement.
var documentName = regexp.MustCompile(`^[\pL\pN][\pL\pN _-]{0,79}\.(txt|md)$`)

func createDocument(folder, name, body string) error {
	if !documentName.MatchString(name) || !filepath.IsLocal(name) || strings.Contains(name, " .") {
		return errors.New("Use a simple name ending in .txt or .md.")
	}
	if len(body) == 0 || len(body) > 1<<20 {
		return errors.New("Enter text up to 1 MiB.")
	}
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("File already exists. Choose another name.")
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(body)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
