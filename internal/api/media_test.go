package api

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"yrm_docker/internal/files"
)

func TestMedia(t *testing.T) {
	root := t.TempDir()
	s := &Server{files: &files.Manager{Roots: []string{root}}}
	get := func(name, rng string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/?path="+url.QueryEscape(filepath.Join(root, name)), nil)
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		s.handleFileMedia(w, r)
		return w
	}
	for _, name := range []string{"a.MP4", "page.html", "fake.pdf"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("<html>0123"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if w := get("a.MP4", "bytes=6-7"); w.Code != 206 || w.Body.String() != "01" || w.Header().Get("Content-Type") != "video/mp4" {
		t.Errorf("part = %d %q %s", w.Code, w.Body, w.Header().Get("Content-Type"))
	}
	if w := get("fake.pdf", ""); w.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("the content decided the type: %s", w.Header().Get("Content-Type"))
	}
	if w := get("page.html", ""); w.Code != 415 {
		t.Errorf("html = %d", w.Code)
	}
	if w := get("../x.mp4", ""); w.Code != 403 {
		t.Errorf("outside = %d", w.Code)
	}
}
