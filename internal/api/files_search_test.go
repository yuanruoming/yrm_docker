package api

import (
	"path/filepath"
	"slices"
	"testing"

	"yrm_docker/internal/db"
)

func TestFavoritesFollowChanges(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Server{store: store}
	p := func(list ...string) []string {
		for i, x := range list {
			list[i] = filepath.FromSlash(x)
		}
		return list
	}
	if _, err := s.changeFavorites(func([]string) []string { return p("/data/a", "/data/a/sub", "/data/ab") }); err != nil {
		t.Fatal(err)
	}
	check := func(step string, want []string) {
		t.Helper()
		if got := s.favorites(); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", step, got, want)
		}
	}
	s.favoriteMoved(p("/data/a")[0], p("/data/new")[0])
	check("renamed", p("/data/new", "/data/new/sub", "/data/ab"))
	s.favoriteMoved(p("/data/new/sub")[0], "")
	check("deleted", p("/data/new", "/data/ab"))
}
