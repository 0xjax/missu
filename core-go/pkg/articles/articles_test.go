package articles

import (
	"math/rand"
	"path/filepath"
	"testing"
)

func TestRealArticlesJSON(t *testing.T) {
	path, err := filepath.Abs(filepath.Join("..", "..", "..", "app", "src", "main", "assets", "articles.json"))
	if err != nil {
		t.Fatalf("resolve articles.json: %v", err)
	}
	repo, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}

	list := repo.List()
	if len(list) != 15 {
		t.Fatalf("article count = %d, want 15", len(list))
	}
	for _, a := range list {
		if a.ID == "" || a.Category == "" || a.Title == "" || a.Summary == "" || len(a.Paragraphs) == 0 {
			t.Fatalf("incomplete article: %+v", a)
		}
	}

	found, ok := repo.GetByID("conflict-and-repair")
	if !ok || found == nil || found.Title == "" {
		t.Fatalf("GetByID(conflict-and-repair) failed: ok=%v found=%+v", ok, found)
	}
	if _, ok := repo.GetByID("missing-article"); ok {
		t.Fatalf("expected false for missing article")
	}

	// SelectNext 应避开 currentID 与 recentIDs
	rng := rand.New(rand.NewSource(42))
	recent := make([]string, 0, 13)
	for i := 1; i < 14; i++ {
		recent = append(recent, list[i].ID)
	}
	next := repo.SelectNext(list[0].ID, recent, rng)
	if next == nil || next.ID != list[14].ID {
		t.Fatalf("SelectNext expected only unread article %s, got %+v", list[14].ID, next)
	}

	// 所有其他文章均在 recentIDs 中时回退到非 currentID
	allOther := append(recent, list[14].ID)
	fallback := repo.SelectNext(list[0].ID, allOther, rng)
	if fallback == nil || fallback.ID == list[0].ID {
		t.Fatalf("SelectNext fallback should avoid currentID %s, got %+v", list[0].ID, fallback)
	}
}
