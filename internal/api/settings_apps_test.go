package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"yrm_docker/internal/db"
)

func TestSafeAppURL(t *testing.T) {
	cases := map[string]bool{
		"http://192.168.0.5:3000": true,
		"https://example.com":     true,
		"smb://nas/share":         true,
		"/relative/path":          true,
		"javascript:alert(1)":     false,
		"JavaScript:alert(1)":     false,
		" java\tscript:alert(1)":  false,
		"data:text/html,<b>x</b>": false,
		"vbscript:msgbox":         false,
	}
	for u, want := range cases {
		if got := safeAppURL(u); got != want {
			t.Errorf("safeAppURL(%q) = %v, want %v", u, got, want)
		}
	}
}

func TestUploadMedia(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Server{store: store}
	const limit = 100 << 10
	type answer struct {
		URL    string
		Exists bool
		Error  string
	}
	upload := func(dir, name string, data []byte) (int, answer) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile("file", name)
		_, _ = part.Write(data)
		_ = form.Close()
		r := httptest.NewRequest("POST", "/", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		s.handleUploadMedia(dir, limit)(w, r)
		var a answer
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return w.Code, a
	}
	count := func(want int) {
		t.Helper()
		if list, err := store.ListWallpapers(); err != nil || len(list) != want {
			t.Errorf("wallpapers = %v, %v, want %d", list, err, want)
		}
	}

	photo := bytes.Repeat([]byte{1}, limit) // exactly the limit still fits
	code, first := upload("wallpapers", "a.JPG", photo)
	if code != 201 || first.Exists {
		t.Fatalf("first upload: %d %+v", code, first)
	}
	saved, err := os.ReadFile(filepath.Join(store.DataDir, "wallpapers", filepath.Base(first.URL)))
	if err != nil || !bytes.Equal(saved, photo) {
		t.Errorf("the saved file differs: %v", err)
	}

	// The same photo under another name is not stored twice.
	if code, a := upload("wallpapers", "copy.png", photo); code != 200 || !a.Exists || a.URL != first.URL {
		t.Errorf("same content: %d %+v", code, a)
	}
	count(1)
	other := bytes.Clone(photo)
	other[limit-1] = 2
	if code, a := upload("wallpapers", "a.jpg", other); code != 201 || a.Exists {
		t.Errorf("same name and size, other content: %d %+v", code, a)
	}
	count(2)

	for _, name := range []string{"a.svg", "a.ico", "a.gif", "a"} {
		if code, a := upload("wallpapers", name, []byte("x")); code != 400 || a.Error == "" {
			t.Errorf("wallpaper %s: %d %+v", name, code, a)
		}
	}
	if code, a := upload("wallpapers", "big.jpg", make([]byte, limit+formOverhead)); code != 400 || a.Error == "" {
		t.Errorf("too large: %d %+v", code, a)
	}
	count(2)

	// Icons keep SVG and ICO, and every app has its own file.
	for _, name := range []string{"a.svg", "a.ico", "a.png", "a.png"} {
		if code, a := upload("icons", name, []byte("x")); code != 201 || a.Exists {
			t.Errorf("icon %s: %d %+v", name, code, a)
		}
	}
}
