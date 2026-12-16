package files

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func TestSearch(t *testing.T) {
	m, root := setup(t)
	for _, f := range []string{
		"BMMS1653 答案.pdf", "other.txt", "school/bmms notes.txt", "school/y2/答案 BMMS.pdf", "bmms/inside.txt", "x/" + partPrefix + "bmms",
	} {
		write(t, filepath.Join(root, filepath.FromSlash(f)), "x")
	}
	find := func(dir, q string) []string {
		var out []string
		more, err := m.Search(context.Background(), dir, q, Guard{SelfDir: filepath.Join(root, "school")}, func(f Found) {
			rel, _ := filepath.Rel(root, filepath.Join(f.Parent, f.Name))
			out = append(out, filepath.ToSlash(rel))
			if f.Writable == (filepath.Base(f.Parent) == "school" || filepath.Base(f.Parent) == "y2") {
				t.Errorf("%s: writable %v", rel, f.Writable)
			}
		})
		if err != nil || more {
			t.Fatalf("%q: %v %v", q, more, err)
		}
		slices.Sort(out)
		return out
	}
	if got := find(root, "bmms"); !slices.Equal(got, []string{"BMMS1653 答案.pdf", "bmms", "school/bmms notes.txt", "school/y2/答案 BMMS.pdf"}) {
		t.Errorf("one word: %q", got)
	}
	if got := find(root, " 答案  bmms "); !slices.Equal(got, []string{"BMMS1653 答案.pdf", "school/y2/答案 BMMS.pdf"}) {
		t.Errorf("two words: %q", got)
	}
	if got := find(filepath.Join(root, "school"), "bmms"); len(got) != 2 {
		t.Errorf("below a folder: %q", got)
	}
	if got := find(root, "  "); got != nil {
		t.Errorf("no words: %q", got)
	}
	if _, err := m.Search(context.Background(), filepath.Dir(root), "a", Guard{}, nil); err != ErrOutside {
		t.Errorf("outside: %v", err)
	}
}

func TestSearchStops(t *testing.T) {
	m, root := setup(t)
	for i := range MaxFound + 1 {
		write(t, filepath.Join(root, fmt.Sprintf("f%d", i)), "")
	}
	n := 0
	more, err := m.Search(context.Background(), root, "f", Guard{}, func(Found) { n++ })
	if n != MaxFound || !more || err != nil {
		t.Errorf("%d %v %v", n, more, err)
	}
}

func TestMovedIsReported(t *testing.T) {
	m, root := setup(t)
	other := t.TempDir()
	m.Roots = append(m.Roots, other)
	write(t, filepath.Join(root, "a", "f.txt"), "x")
	write(t, filepath.Join(root, "box", "g.txt"), "x")
	var got []string
	m.Moved = func(from, to string) { got = append(got, from, to) }
	if err := m.Rename(filepath.Join(root, "a"), "b", Guard{}); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][2]string{{filepath.Join(root, "b"), filepath.Join(root, "box")}, {filepath.Join(root, "box", "b"), other}} {
		if st := runJob(t, m, JobRequest{Kind: "move", Items: []JobItem{{Path: step[0]}}, Dest: step[1]}, Guard{}); st.State != "done" {
			t.Fatalf("%+v", st)
		}
	}
	want := []string{filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "b"), filepath.Join(root, "box", "b"),
		filepath.Join(root, "box", "b"), filepath.Join(other, "b")}
	if !slices.Equal(got, want) {
		t.Errorf("%q\nwant %q", got, want)
	}
}
