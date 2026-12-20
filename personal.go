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
	return changeNote(db, "", s)
}

// A single conditional statement preserves the original on conflict or overflow.
func changeNote(db interface {
	Exec(string, ...any) (sql.Result, error)
}, old, s string) error {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > 600 {
		return errors.New("Use 1 to 600 characters per memory.")
	}
	var result sql.Result
	var err error
	if old == "" {
		result, err = db.Exec(`INSERT OR IGNORE INTO memories(note) SELECT ? WHERE
 (SELECT COALESCE(SUM(length(note)),0) FROM memories)+length(?)<=3600`, s, s)
	} else {
		result, err = db.Exec(`UPDATE OR IGNORE memories SET note=? WHERE note=? AND
 (SELECT COALESCE(SUM(length(note)),0) FROM memories WHERE note<>?)+length(?)<=3600`, s, old, old, s)
	}
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return errors.New("Check for duplicates, changed memories or the 3,600 character limit.")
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

// Give older memories stable graph IDs without changing their text or order.
func initGraph(db *sql.DB) error {
	_, err := db.Exec(`
 CREATE TABLE IF NOT EXISTS nodes(id INTEGER PRIMARY KEY AUTOINCREMENT,note TEXT UNIQUE,category TEXT DEFAULT '',x REAL,y REAL);
 INSERT INTO nodes(note) SELECT note FROM memories WHERE note NOT IN(SELECT note FROM nodes) ORDER BY rowid;
 CREATE TABLE IF NOT EXISTS edges(a INTEGER,b INTEGER,PRIMARY KEY(a,b));
 CREATE TRIGGER IF NOT EXISTS node_add AFTER INSERT ON memories BEGIN INSERT INTO nodes(note) VALUES(new.note); END;
 CREATE TRIGGER IF NOT EXISTS node_edit AFTER UPDATE ON memories BEGIN UPDATE nodes SET note=new.note WHERE note=old.note; END;
 CREATE TRIGGER IF NOT EXISTS node_remove AFTER DELETE ON memories BEGIN
 DELETE FROM edges WHERE (SELECT id FROM nodes WHERE note=old.note) IN (a,b);
 DELETE FROM nodes WHERE note=old.note;
 END;`)
	return err
}

type memoryNode struct {
	ID             int
	Note, Category string
	X, Y           *float64
}
type memoryGraph struct {
	Nodes []memoryNode
	Links [][2]int
}

func graph(db *sql.DB) (memoryGraph, error) {
	g := memoryGraph{Nodes: []memoryNode{}, Links: [][2]int{}}
	rows, err := db.Query("SELECT id,note,category,x,y FROM nodes ORDER BY id")
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var n memoryNode
		if err := rows.Scan(&n.ID, &n.Note, &n.Category, &n.X, &n.Y); err != nil {
			return g, err
		}
		g.Nodes = append(g.Nodes, n)
	}
	if err := rows.Err(); err != nil {
		return g, err
	}
	links, err := db.Query("SELECT a,b FROM edges")
	if err != nil {
		return g, err
	}
	defer links.Close()
	for links.Next() {
		var pair [2]int
		if err := links.Scan(&pair[0], &pair[1]); err != nil {
			return g, err
		}
		g.Links = append(g.Links, pair)
	}
	return g, links.Err()
}
func saveNode(db *sql.DB, old, note, category string, links []int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := changeNote(tx, old, note); err != nil {
		return err
	}
	var id int
	if err := tx.QueryRow("UPDATE nodes SET category=? WHERE note=? RETURNING id", category, strings.TrimSpace(note)).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM edges WHERE ? IN (a,b)", id); err != nil {
		return err
	}
	for _, other := range links {
		if other == id {
			continue
		}
		if _, err := tx.Exec("INSERT OR IGNORE INTO edges SELECT ?,? WHERE EXISTS(SELECT 1 FROM nodes WHERE id=?)", min(id, other), max(id, other), other); err != nil {
			return err
		}
	}
	return tx.Commit()
}
