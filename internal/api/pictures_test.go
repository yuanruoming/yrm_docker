package api

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yrm_docker/internal/files"
	"yrm_docker/internal/thumbs"
)

func TestPictures(t *testing.T) {
	root := t.TempDir()
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewGray(image.Rect(0, 0, 960, 600)))
	write := func(name string, data []byte) string {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("a.png", buf.Bytes())
	page := write("page.jpg", []byte("<html><script>alert(1)</script>"))
	svg := write("a.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	outside := filepath.Join(t.TempDir(), "x.png")
	_ = os.WriteFile(outside, buf.Bytes(), 0o600)

	s := &Server{files: &files.Manager{Roots: []string{root}}, thumbs: thumbs.New(t.TempDir(), 1<<20)}
	get := func(h http.HandlerFunc, p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", "/?path="+url.QueryEscape(p), nil))
		return w
	}
	if w := get(s.handleFileView, good); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), buf.Bytes()) {
		t.Errorf("view = %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if w := get(s.handleFilePicture, good); strings.TrimSpace(w.Body.String()) != `{"height":600,"width":960}` {
		t.Errorf("picture = %s", w.Body.String())
	}
	if w := get(s.handleFileThumb, good); w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("thumb = %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	for _, h := range []http.HandlerFunc{s.handleFileView, s.handleFilePicture, s.handleFileThumb} {
		for p, want := range map[string]int{page: 415, svg: 415, outside: 403, filepath.Join(root, "none.png"): 404} {
			if w := get(h, p); w.Code != want {
				t.Errorf("%s = %d, want %d", filepath.Base(p), w.Code, want)
			}
		}
	}
}
