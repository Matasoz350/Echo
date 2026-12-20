package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFactBoundaries(t *testing.T) {
	for input, want := range map[string][]string{
		"Every time you chat with me call me River I am 30 years old. I live in Rome. My birthday is May 2. My main language is Italian so sometimes I ask for translations. I love sailing, drawing and music, play all kinds of games like tennis, chess. I am active": {
			"Call me River", "I am 30 years old", "I live in Rome", "My birthday is May 2", "My main language is Italian", "sometimes I ask for translations", "I love sailing", "I love drawing", "I love music", "I play all kinds of games", "I play tennis", "I play chess", "I am active"},
		"My name is River and I am a student. I speak French and Finnish": {"My name is River", "I am a student", "I speak French", "I speak Finnish"},
		"I enjoy cycling, swimming, and cycling":                          {"I enjoy cycling", "I enjoy swimming"},
		"I live in London, UK. My birthday is April 10, 1996.":            {"I live in London, UK", "My birthday is April 10, 1996"},
		"I only play hockey when I have time":                             {"I only play hockey when I have time"},
		"I prefer cats or dogs":                                           {"I prefer cats or dogs"},
		"My hobbies are coding, reading and art":                          {"Hobby: coding", "Hobby: reading", "Hobby: art"},
		"Mėgstu muziką, keliones ir šokius":                               {"Mėgstu muziką", "Mėgstu keliones", "Mėgstu šokius"},
		"red, green, blue":                                                {"red", "green", "blue"},
		"- tea\n- coffee\n- water":                                        {"tea", "coffee", "water"},
	} {
		got := splitFacts(input)
		if !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	}
}

func TestFactMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := database(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("PRAGMA user_version=0; INSERT INTO memories(note) VALUES ('I enjoy sailing, cycling and chess.'),('I enjoy chess'); UPDATE nodes SET x=5,y=6,category='Personal' WHERE id=1; INSERT INTO edges VALUES(1,2)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 {
		db, err = database(path)
		if err != nil {
			t.Fatal(err)
		}
		g, e := graph(db)
		if e != nil || len(g.Nodes) != 3 || len(g.Links) != 1 || g.Nodes[0].Note != "I enjoy sailing" || *g.Nodes[0].X != 5 || g.Nodes[2].Category != "Personal" {
			t.Fatal(e, g)
		}
		db.Close()
	}
}
func TestFactTransactions(t *testing.T) {
	db, err := database(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := saveNode(db, "", "I love art and music", "Ideas", nil); err != nil {
		t.Fatal(err)
	}
	result, err := saveFacts(db, "I love art, travel and cooking")
	if err != nil || len(result.Added) != 2 || len(result.IDs) != 3 {
		t.Fatal(err, result)
	}
	if err := saveNode(db, "I love travel", "I love cycling", "Personal", nil); err != nil {
		t.Fatal(err)
	}
	if err := undoFacts(db, result.Added); err != nil {
		t.Fatal(err)
	}
	if _, err := saveFacts(db, "This must roll back. "+strings.Repeat("x", 601)); err == nil {
		t.Fatal("oversized fact accepted")
	}
	n, err := notes(db)
	if err != nil || !slices.Equal(n, []string{"I love art", "I love music", "I love cycling"}) {
		t.Fatal(n, err)
	}
}

func TestExistingFactsMigration(t *testing.T) {
	db, err := database(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("PRAGMA user_version=0; INSERT INTO memories(note) VALUES ('I enjoy art and tea'),('I enjoy tea'),('I enjoy art'),('Other'); INSERT INTO edges VALUES(1,4)"); err != nil {
		t.Fatal(err)
	}
	if err := migrateFacts(db); err != nil {
		t.Fatal(err)
	}
	g, err := graph(db)
	if err != nil || len(g.Nodes) != 3 || len(g.Links) != 1 || g.Links[0] != [2]int{3, 4} {
		t.Fatal(g, err)
	}
}
