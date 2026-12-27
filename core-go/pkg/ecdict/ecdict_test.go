package ecdict

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestFallbackAndMorphology(t *testing.T) {
	dict := New()
	if dict.HasFullDB() {
		t.Fatalf("expected HasFullDB=false initially")
	}

	cases := []struct {
		query    string
		wantWord string
	}{
		{"sword", "sword"},
		{"Swords", "sword"},
		{"“Dungeon’s!”", "dungeon"},
		{"enemies", "enemy"},
		{"knives", "knife"},
		{"wolves", "wolf"},
		{"torches", "torch"},
		{"slashed", "slash"},
		{"gazed", "gaze"},
		{"stopped", "stop"},
		{"blazing", "blaze"},
		{"running", "run"},
		{"dying", "die"},
		{"fiercely", "fierce"},
		{"heavily", "heavy"},
		{"magically", "magical"},
		{"darker", "dark"},
		{"ephemeral", "ephemeral"},
	}

	for _, tc := range cases {
		entry, ok := dict.Lookup(tc.query)
		if !ok || entry == nil {
			t.Fatalf("Lookup(%q) failed", tc.query)
		}
		if entry.Word != tc.wantWord {
			t.Fatalf("Lookup(%q).Word = %q, want %q", tc.query, entry.Word, tc.wantWord)
		}
		if entry.Translation == "" {
			t.Fatalf("Lookup(%q) empty translation", tc.query)
		}
	}

	if _, ok := dict.Lookup("   !!!   "); ok {
		t.Fatalf("expected false for punctuation-only input")
	}
	if _, ok := dict.Lookup("xyzzyplughnotaword"); ok {
		t.Fatalf("expected false for unknown word")
	}
}

func TestLoadSQLiteStardict(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "ecdict.db")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("create ecdict test db: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE stardict (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			word TEXT NOT NULL UNIQUE,
			phonetic TEXT,
			definition TEXT,
			translation TEXT,
			exchange TEXT
		);
		INSERT INTO stardict(word, phonetic, definition, translation, exchange) VALUES
			('serendipity', 'ˌserənˈdɪpəti', 'fortunate discovery by chance', 'n. 机缘巧合；意外发现珍奇事物的运气', ''),
			('glimmer', 'ˈɡlɪmər', 'shine faintly with a wavering light', 'v./n. 微光；闪烁', 'p:glimmered/i:glimmering');
	`)
	if err != nil {
		t.Fatalf("seed stardict: %v", err)
	}
	_ = db.Close()

	dict := New()
	defer dict.Close()
	if err := dict.LoadDB(dbPath); err != nil {
		t.Fatalf("LoadDB: %v", err)
	}
	if !dict.HasFullDB() {
		t.Fatalf("expected HasFullDB=true after LoadDB")
	}

	e, ok := dict.Lookup("Serendipity")
	if !ok || e.Word != "serendipity" || !strings.Contains(e.Translation, "机缘巧合") {
		t.Fatalf("Lookup(Serendipity) = (%+v, %v)", e, ok)
	}

	// 词形还原命中外部 SQLite
	e2, ok := dict.Lookup("glimmering")
	if !ok || e2.Word != "glimmer" {
		t.Fatalf("Lookup(glimmering) = (%+v, %v)", e2, ok)
	}

	// 外部 SQLite 未收录时仍回落至内置词表
	e3, ok := dict.Lookup("mana")
	if !ok || e3.Word != "mana" {
		t.Fatalf("Lookup(mana) fallback = (%+v, %v)", e3, ok)
	}
}
