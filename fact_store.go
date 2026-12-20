package main

import (
	"database/sql"
	"errors"
	"unicode/utf8"
)

type savedFact struct {
	ID   int
	Note string
}
type factResult struct {
	Added []savedFact
	IDs   []int
}

func factIndex(tx *sql.Tx) (map[string]savedFact, error) {
	rows, err := tx.Query("SELECT id,note FROM nodes ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	existing := map[string]savedFact{}
	for rows.Next() {
		var f savedFact
		if err := rows.Scan(&f.ID, &f.Note); err != nil {
			return nil, err
		}
		existing[factKey(f.Note)] = f
	}
	return existing, rows.Err()
}

// One transaction for the whole paragraph. Keep the primary node's ID,
// position and links when replacing a legacy paragraph or editing a node.
func writeFacts(tx *sql.Tx, old, text, category string) (factResult, error) {
	result := factResult{Added: []savedFact{}, IDs: []int{}}
	parts := splitFacts(text)
	if len(parts) == 0 {
		return result, errors.New("Enter a memory.")
	}
	index, err := factIndex(tx)
	if err != nil {
		return result, err
	}
	primary := old
	if old != "" {
		delete(index, factKey(old))
	}
	for _, part := range parts {
		key := factKey(part)
		if known, ok := index[key]; ok {
			result.IDs = append(result.IDs, known.ID)
			continue
		}
		if err := changeNote(tx, primary, part); err != nil {
			return result, err
		}
		f := savedFact{Note: part}
		if err := tx.QueryRow("UPDATE nodes SET category=? WHERE note=? RETURNING id", category, part).Scan(&f.ID); err != nil {
			return result, err
		}
		result.Added = append(result.Added, f)
		result.IDs = append(result.IDs, f.ID)
		index[key] = f
		primary = ""
	}
	return result, nil
}
func saveFacts(db *sql.DB, text string) (factResult, error) {
	tx, err := db.Begin()
	if err != nil {
		return factResult{}, err
	}
	defer tx.Rollback()
	result, err := writeFacts(tx, "", text, "")
	if err != nil {
		return factResult{}, err
	}
	return result, tx.Commit()
}
func undoFacts(db *sql.DB, added []savedFact) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, f := range added {
		if _, err := tx.Exec("DELETE FROM memories WHERE note=? AND EXISTS(SELECT 1 FROM nodes WHERE id=? AND note=?)", f.Note, f.ID, f.Note); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Run once. An oversized expansion leaves that source intact. Everything
// else, including the migration marker, commits together.
func migrateFacts(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= 1 {
		return nil
	}
	rows, err := tx.Query("SELECT note,category FROM nodes ORDER BY id")
	if err != nil {
		return err
	}
	var old [][2]string
	for rows.Next() {
		var pair [2]string
		if err := rows.Scan(&pair[0], &pair[1]); err != nil {
			rows.Close()
			return err
		}
		old = append(old, pair)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, pair := range old {
		text := pair[0]
		parts := splitFacts(text)
		tooLong := false
		for _, part := range parts {
			if utf8.RuneCountInString(part) > 600 {
				tooLong = true
			}
		}
		if len(parts) < 2 || tooLong {
			continue
		}
		if _, err := tx.Exec("SAVEPOINT paragraph"); err != nil {
			return err
		}
		result, err := writeFacts(tx, text, text, pair[1])
		if err != nil && !errors.Is(err, errMemoryLimit) {
			return err
		}
		if err == nil && len(result.Added) == 0 {
			// All pieces already exist. Preserve external links on the first piece.
			if err := mergeSource(tx, text, result.IDs[0]); err != nil {
				return err
			}
		}
		if err != nil {
			if _, err := tx.Exec("ROLLBACK TO paragraph"); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("RELEASE paragraph"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("PRAGMA user_version=1"); err != nil {
		return err
	}
	return tx.Commit()
}

func mergeSource(tx *sql.Tx, source string, target int) error {
	var old int
	if err := tx.QueryRow("SELECT id FROM nodes WHERE note=?", source).Scan(&old); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO edges(a,b)
 SELECT min(?,other),max(?,other) FROM (
 SELECT b AS other FROM edges WHERE a=? UNION SELECT a FROM edges WHERE b=?
 ) WHERE other<>?`, target, target, old, old, target); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM memories WHERE note=?", source)
	return err
}
