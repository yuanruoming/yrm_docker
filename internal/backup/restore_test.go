package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStage(t *testing.T) {
	old := map[string]string{"a": "old", "only-old": "x", "sub/f": "old", "lost+found/l": "l"}
	fresh := map[string]string{"a": "new", "only-new": "y", "sub/g": "new"}
	for _, partial := range []bool{false, true} {
		make := func() Stage {
			s := Stage{Dir: filepath.Join(t.TempDir(), "data"), Name: ".stage", Partial: partial}
			for n, c := range old {
				put(t, filepath.Join(s.Dir, n), c)
			}
			if err := s.Prepare(); err != nil {
				t.Fatal(err)
			}
			for n, c := range fresh {
				put(t, filepath.Join(s.New(), n), c)
			}
			return s
		}
		want := map[string]string{"a": "new", "only-new": "y", "sub/g": "new", "lost+found/l": "l"}
		if partial {
			want["only-old"] = "x"
		}

		s := make()
		if err := s.Swap(); err != nil {
			t.Fatal(err)
		}
		if err := s.Finish(); err != nil {
			t.Fatal(err)
		}
		if err := s.Finish(); err != nil { // a second run after a restart
			t.Error(err)
		}
		if got := tree(t, s.Dir); !reflect.DeepEqual(got, want) {
			t.Errorf("partial=%v: %v", partial, got)
		}

		// Undo before, in the middle of, and after the swap.
		for stopAt := 0; stopAt < 9; stopAt++ {
			s := make()
			interruptedSwap(t, s, stopAt)
			for range 2 {
				if err := s.Undo(); err != nil {
					t.Fatal(err)
				}
			}
			if got := tree(t, s.Dir); !reflect.DeepEqual(got, old) {
				t.Errorf("partial=%v, stopped at %d: %v", partial, stopAt, got)
			}
		}
	}
}

// interruptedSwap does the renames of Swap one by one and stops after n of them.
func interruptedSwap(t *testing.T, s Stage, n int) {
	t.Helper()
	if n == 0 {
		return
	}
	incoming, _ := names(s.New())
	outgoing := incoming
	if !s.Partial {
		outgoing, _ = names(s.Dir)
	}
	_ = os.Mkdir(s.path("old"), 0o700)
	_ = os.WriteFile(s.path("names"), []byte(`["`+strings.Join(incoming, `","`)+`"]`), 0o600)
	step := func(from, to string) {
		if n--; n > 0 && exists(from) {
			if err := os.Rename(from, to); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, x := range outgoing {
		if !s.keeps(x) {
			step(filepath.Join(s.Dir, x), s.path("old", x))
		}
	}
	for _, x := range incoming {
		step(s.path("new", x), filepath.Join(s.Dir, x))
	}
}

func TestUndoRemovesCreatedFolder(t *testing.T) {
	s := Stage{Dir: filepath.Join(t.TempDir(), "new-project"), Name: ".stage", Partial: true, Created: true}
	if err := s.Prepare(); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(s.New(), "f"), "x")
	if err := s.Swap(); err != nil {
		t.Fatal(err)
	}
	if err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if exists(s.Dir) {
		t.Error("the folder is still there")
	}
}

func TestExtractorStaysInside(t *testing.T) {
	base := t.TempDir()
	put(t, filepath.Join(base, "outside", "f"), "safe")
	in := filepath.Join(base, "in")
	_ = os.Mkdir(in, 0o755)
	if err := os.Symlink(filepath.Join(base, "outside"), filepath.Join(in, "link")); err != nil {
		t.Skip(err)
	}
	e, err := NewExtractor(in)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, name := range []string{"link/f", "link/new", "../outside/new"} {
		hdr := &tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: 3}
		if err := e.Put(hdr, name, "", strings.NewReader("bad")); err == nil {
			t.Errorf("%s was written", name)
		}
	}
	if got := tree(t, filepath.Join(base, "outside")); len(got) != 1 || got["f"] != "safe" {
		t.Errorf("outside: %v", got)
	}
	for _, name := range []string{"../x", "/x", "a/../../x", ""} {
		if _, err := EntryName(name); err == nil {
			t.Errorf("EntryName(%q) was accepted", name)
		}
	}
}

func TestReadNoticesDamage(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "d", "f"), strings.Repeat("some content ", 9000))
	var buf bytes.Buffer
	w, _ := NewWriter(&buf, Manifest{App: App})
	if err := w.Add(context.Background(), filepath.Join(dir, "d"), "project/d"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	read := func(b []byte) (n int, err error) {
		file := filepath.Join(dir, "b.tar.gz")
		put(t, file, string(b))
		err = Read(context.Background(), file, func(int64) {}, func(_ *tar.Header, _ io.Reader) error { n++; return nil })
		return n, err
	}
	if n, err := read(buf.Bytes()); n != 2 || err != nil {
		t.Errorf("read %d entries, %v", n, err)
	}
	if _, err := read(buf.Bytes()[:buf.Len()-4]); err == nil {
		t.Error("a file that ends early was accepted")
	}
	bad := bytes.Clone(buf.Bytes())
	bad[len(bad)-6] ^= 1 // the checksum
	if _, err := read(bad); err == nil {
		t.Error("a wrong checksum was accepted")
	}
}
