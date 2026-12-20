package api

import (
	"strings"
	"testing"

	"yrm_docker/internal/db"
)

func TestCheckCategoryName(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	media, err := store.CreateCategory(db.Category{Name: "Media"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{store: store}
	for _, c := range []struct {
		name string
		id   int64
		ok   bool
	}{
		{" Games ", 0, true},
		{"media", 0, false},
		{"media", media.ID, true}, // only its capitals change
		{"other", 0, false},
		{"  ", 0, false},
		{strings.Repeat("影", 20), 0, true},
		{strings.Repeat("a", 21), 0, false},
	} {
		got, err := s.checkCategoryName(c.name, c.id)
		if (err == nil) != c.ok || c.ok && got != strings.TrimSpace(c.name) {
			t.Errorf("checkCategoryName(%q, %d) = %q, %v", c.name, c.id, got, err)
		}
	}
}
