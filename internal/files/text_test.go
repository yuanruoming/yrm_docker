package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestTextKeepsEncodingAndLineEnds(t *testing.T) {
	gbk, err := simplifiedchinese.GBK.NewEncoder().String("第一行\r\n第二行\r\n")
	if err != nil {
		t.Fatal(err)
	}
	gbkWant, _ := simplifiedchinese.GBK.NewEncoder().String("第一行\r\n改过\r\n新的\r\n")
	cases := []struct{ name, raw, shown, edited, want string }{
		{"utf-8", "a\nb\n", "a\nb\n", "a\nc\n", "a\nc\n"},
		{"empty", "", "", "x", "x"},
		{"windows", "a\r\nb", "a\nb", "a\nb\nc", "a\r\nb\r\nc"},
		{"bom", "\xEF\xBB\xBFa\r\n", "a\n", "b\n", "\xEF\xBB\xBFb\r\n"},
		{"utf-16", "\xFF\xFEa\x00\r\x00\n\x00", "a\n", "中\n", "\xFF\xFE\x2D\x4E\r\x00\n\x00"},
		{"gbk", gbk, "第一行\n第二行\n", "第一行\n改过\n新的\n", gbkWant},
		{"latin", "caf\xE9\n", "café\n", "café é\n", "caf\xE9 \xE9\n"},
		{"mixed", "a\nb\r\nc\r\nd\r\n", "a\nb\nc\nd\n", "a\nb\nX\nY\nd\n", "a\nb\r\nX\r\nY\r\nd\r\n"},
		{"progress bar", "10%\r20%\r\ndone\n", "10%\n20%\ndone\n", "10%\n20%\ndone!\n", "10%\r20%\r\ndone!\n"},
	}
	m, root := setup(t)
	for _, c := range cases {
		p := filepath.Join(root, "f.txt")
		write(t, p, c.raw)
		got, err := m.ReadText(p, Guard{})
		if err != nil || got.Content != c.shown || got.Locked != "" {
			t.Fatalf("%s: %+v %v", c.name, got, err)
		}
		if _, err := m.SaveText(p, got.Content, got.Version, false, Guard{}); err != nil || read(t, p) != c.raw {
			t.Errorf("%s: saved unchanged: %q %v", c.name, read(t, p), err)
		}
		if _, err := m.SaveText(p, c.edited, got.Version, false, Guard{}); err != nil || read(t, p) != c.want {
			t.Errorf("%s: got %q, want %q (%v)", c.name, read(t, p), c.want, err)
		}
	}
}

func TestTextRefusesOtherFiles(t *testing.T) {
	m, root := setup(t)
	for name, c := range map[string]struct {
		raw  string
		want error
	}{
		"zero":  {"PK\x03\x04\x00\x00", ErrNotText},
		"bytes": {"\x89PNG\r\n\x1a\n\x01\x02\xff", ErrNotText},
		"large": {strings.Repeat("x", MaxText+1), ErrTooLarge},
	} {
		p := filepath.Join(root, name)
		write(t, p, c.raw)
		if _, err := m.ReadText(p, Guard{}); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	p := filepath.Join(root, "latin")
	write(t, p, "caf\xE9\n")
	got, _ := m.ReadText(p, Guard{})
	if _, err := m.SaveText(p, "中文", got.Version, false, Guard{}); err == nil || read(t, p) != "caf\xE9\n" {
		t.Errorf("characters the encoding lacks: %v %q", err, read(t, p))
	}
}

func TestTextNoticesChanges(t *testing.T) {
	m, root := setup(t)
	p := filepath.Join(root, "a.conf")
	write(t, p, "one")
	got, _ := m.ReadText(p, Guard{})
	before, _ := os.Stat(p)
	write(t, p, "two")
	if _, err := m.SaveText(p, "mine", got.Version, false, Guard{}); !errors.Is(err, ErrChanged) || read(t, p) != "two" {
		t.Fatalf("overwrote a change: %v %q", err, read(t, p))
	}
	v, err := m.SaveText(p, "mine", got.Version, true, Guard{})
	if err != nil || read(t, p) != "mine" {
		t.Fatalf("force: %v %q", err, read(t, p))
	}
	if _, err := m.SaveText(p, "m", v, false, Guard{}); err != nil || read(t, p) != "m" {
		t.Fatalf("second save: %v %q", err, read(t, p))
	}
	if after, _ := os.Stat(p); !os.SameFile(before, after) {
		t.Error("the file was replaced instead of written in place")
	}
}

func TestTextGuard(t *testing.T) {
	m, root := setup(t)
	app, self := filepath.Join(root, "app"), filepath.Join(root, "self")
	g := Guard{SelfDir: self, Projects: []string{app, self}, Files: []string{filepath.Join(app, "compose.yaml")}}
	for name, want := range map[string]string{
		"app/compose.yaml": "compose", "app/.env": "compose", "app/data/.env": "", "app/nginx.conf": "", "self/notes.txt": "readonly",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		write(t, p, "x")
		got, err := m.ReadText(p, g)
		if err != nil || got.Locked != want {
			t.Errorf("%s: locked %q %v", name, got.Locked, err)
		}
		_, err = m.SaveText(p, "y", got.Version, true, g)
		if (err != nil) != (want != "") {
			t.Errorf("%s: save %v", name, err)
		}
	}
	link := filepath.Join(root, "link.yaml")
	if err := os.Symlink(filepath.Join("app", "compose.yaml"), link); err != nil {
		t.Skip("no links here")
	}
	if got, _ := m.ReadText(link, g); got.Locked != "compose" {
		t.Error("a link to a compose file can be edited")
	}
}
