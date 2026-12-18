package files

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func runJob(t *testing.T, m *Manager, req JobRequest, g Guard) JobStatus {
	t.Helper()
	s, err := m.StartJob(req, g)
	if err != nil {
		t.Fatalf("%s: %v", req.Kind, err)
	}
	<-m.jobs[s.ID].finished
	return m.jobs[s.ID].snapshot()
}

func items(conflict string, paths ...string) []JobItem {
	var out []JobItem
	for _, p := range paths {
		out = append(out, JobItem{Path: p, Conflict: conflict})
	}
	return out
}

func noTemps(t *testing.T, dir string) {
	t.Helper()
	list, _ := os.ReadDir(dir)
	for _, e := range list {
		if strings.HasPrefix(e.Name(), partPrefix) {
			t.Errorf("left behind: %s", e.Name())
		}
	}
}

// Two roots stand for two disks: moving between them copies.
func twoRoots(t *testing.T) (m *Manager, a, b string) {
	t.Helper()
	_, a = setup(t)
	_, b = setup(t)
	return &Manager{Roots: []string{a, b}}, a, b
}

func TestCopyAndMove(t *testing.T) {
	m, a, b := twoRoots(t)
	write(t, filepath.Join(a, "dir", "sub", "x.txt"), "one")
	write(t, filepath.Join(a, "f.txt"), "new")
	write(t, filepath.Join(b, "f.txt"), "old")
	date := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = os.Chtimes(filepath.Join(a, "dir", "sub", "x.txt"), date, date)

	s := runJob(t, m, JobRequest{Kind: "copy", Items: items("keep", filepath.Join(a, "dir"), filepath.Join(a, "f.txt")), Dest: b}, Guard{})
	if s.State != "done" || s.Done != 6 || s.Total != 6 || s.Result != "dir" {
		t.Errorf("copy = %+v", s)
	}
	if read(t, filepath.Join(b, "dir", "sub", "x.txt")) != "one" || read(t, filepath.Join(b, "f (1).txt")) != "new" || read(t, filepath.Join(b, "f.txt")) != "old" {
		t.Error("wrong copies")
	}
	if info, _ := os.Stat(filepath.Join(b, "dir", "sub", "x.txt")); !info.ModTime().Equal(date) {
		t.Errorf("date = %v", info.ModTime())
	}
	// Copying into the same folder makes a second one.
	runJob(t, m, JobRequest{Kind: "copy", Items: items("keep", filepath.Join(a, "dir")), Dest: a}, Guard{})
	if read(t, filepath.Join(a, "dir (1)", "sub", "x.txt")) != "one" {
		t.Error("no duplicate")
	}

	// To another disk, replacing.
	if s := runJob(t, m, JobRequest{Kind: "move", Items: items("replace", filepath.Join(a, "f.txt")), Dest: b}, Guard{}); s.State != "done" {
		t.Errorf("move = %+v", s)
	}
	if exists(filepath.Join(a, "f.txt")) || read(t, filepath.Join(b, "f.txt")) != "new" {
		t.Error("not moved")
	}
	// On the same disk.
	if s := runJob(t, m, JobRequest{Kind: "move", Items: items("", filepath.Join(a, "dir", "sub")), Dest: a}, Guard{}); s.State != "done" || s.Total != 0 {
		t.Errorf("rename = %+v", s)
	}
	if read(t, filepath.Join(a, "sub", "x.txt")) != "one" {
		t.Error("not renamed")
	}
	noTemps(t, a)
	noTemps(t, b)
}

func TestTransferRefusals(t *testing.T) {
	m, a, b := twoRoots(t)
	compose := filepath.Join(a, "app", "compose.yaml")
	write(t, compose, "x")
	write(t, filepath.Join(a, "panel", "data", "db"), "x")
	write(t, filepath.Join(b, "app"), "a file")
	g := Guard{SelfDir: filepath.Join(a, "panel"), Projects: []string{filepath.Join(a, "app"), filepath.Join(a, "panel")}, Files: []string{compose}}
	for name, req := range map[string]JobRequest{
		"into itself":       {Kind: "copy", Items: items("keep", filepath.Join(a, "app")), Dest: filepath.Join(a, "app")},
		"move project":      {Kind: "move", Items: items("keep", filepath.Join(a, "app")), Dest: b},
		"move compose file": {Kind: "move", Items: items("keep", compose), Dest: b},
		"move root":         {Kind: "move", Items: items("keep", a), Dest: b},
		"out of panel":      {Kind: "move", Items: items("keep", filepath.Join(a, "panel", "data")), Dest: b},
		"into panel":        {Kind: "copy", Items: items("keep", compose), Dest: filepath.Join(a, "panel")},
		"same folder":       {Kind: "move", Items: items("keep", filepath.Join(b, "app")), Dest: b},
		"outside":           {Kind: "copy", Items: items("keep", filepath.Dir(a)), Dest: b},
		"to outside":        {Kind: "copy", Items: items("keep", compose), Dest: filepath.Dir(a)},
		"compress over":     {Kind: "compress", Items: items("", compose), Dest: b, Name: "app"},
		"unknown":           {Kind: "x", Items: items("", compose), Dest: b},
	} {
		if s, err := m.StartJob(req, g); err == nil {
			t.Errorf("%s: started: %+v", name, s)
		}
	}
	// A folder never replaces a file, and a taken name is not overwritten by accident.
	for _, conflict := range []string{"", "replace"} {
		if s := runJob(t, m, JobRequest{Kind: "copy", Items: items(conflict, filepath.Join(a, "app")), Dest: b}, g); s.State != "error" {
			t.Errorf("%q: %+v", conflict, s)
		}
	}
	if read(t, filepath.Join(b, "app")) != "a file" || !exists(compose) {
		t.Error("something changed")
	}
	if m.Delete(compose, g) == nil || m.Rename(compose, "x", g) == nil {
		t.Error("the compose file can be removed")
	}
	noTemps(t, b)
}

func TestNoSpace(t *testing.T) {
	m, a, b := twoRoots(t)
	write(t, filepath.Join(a, "f"), "12345")
	m.FreeSpace = func(string) int64 { return 4 }
	s := runJob(t, m, JobRequest{Kind: "copy", Items: items("", filepath.Join(a, "f")), Dest: b}, Guard{})
	if s.State != "error" || s.Error != ErrNoSpace.Error() || exists(filepath.Join(b, "f")) {
		t.Errorf("%+v", s)
	}
}

func TestCancelAndLeftovers(t *testing.T) {
	m, a, b := twoRoots(t)
	m.StateFile = filepath.Join(t.TempDir(), "jobs.json")
	write(t, filepath.Join(a, "f"), strings.Repeat("x", 100))
	entered, release := make(chan bool), make(chan bool)
	m.FreeSpace = func(string) int64 { entered <- true; <-release; return -1 }
	done := make(chan JobStatus)
	go func() {
		done <- runJob(t, m, JobRequest{Kind: "copy", Items: items("", filepath.Join(a, "f")), Dest: b}, Guard{})
	}()
	<-entered
	m.CancelJob(m.Jobs()[0].ID)
	m.FreeSpace = nil
	close(release)
	if s := <-done; s.State != "canceled" || exists(filepath.Join(b, "f")) {
		t.Errorf("%+v", s)
	}
	noTemps(t, b)

	// Killed halfway: the next start cleans up, and only what belongs to jobs.
	left := filepath.Join(b, jobPrefix+"abc-0")
	write(t, filepath.Join(left, "half"), "x")
	write(t, filepath.Join(b, "mine"), "x")
	m.rememberTemp(left, true)
	m.rememberTemp(filepath.Join(b, "mine"), true)
	(&Manager{Roots: m.Roots, StateFile: m.StateFile}).RemoveLeftovers()
	if exists(left) || !exists(filepath.Join(b, "mine")) {
		t.Error("wrong cleanup")
	}
}

func TestCompressAndExtract(t *testing.T) {
	m, a, b := twoRoots(t)
	big := make([]byte, 3<<20)
	_, _ = rand.Read(big[:1<<20])
	write(t, filepath.Join(a, "照片", "a.txt"), "hello")
	write(t, filepath.Join(a, "照片", "big.bin"), string(big))
	if err := os.Mkdir(filepath.Join(a, "照片", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := runJob(t, m, JobRequest{Kind: "compress", Items: items("", filepath.Join(a, "照片")), Dest: a, Name: "照片.zip"}, Guard{})
	if s.State != "done" || s.Done != s.Total || s.Total != int64(len(big))+5 {
		t.Fatalf("%+v", s)
	}
	zipFile := filepath.Join(a, "照片.zip")
	for range 2 {
		if s := runJob(t, m, JobRequest{Kind: "extract", Items: items("", zipFile), Dest: b}, Guard{}); s.State != "done" || s.Done != s.Total {
			t.Fatalf("%+v", s)
		}
	}
	// One folder, not 照片/照片; the second time next to the first.
	for _, dir := range []string{"照片", "照片 (1)"} {
		if read(t, filepath.Join(b, dir, "a.txt")) != "hello" || read(t, filepath.Join(b, dir, "big.bin")) != string(big) || !exists(filepath.Join(b, dir, "empty")) {
			t.Errorf("%s is wrong", dir)
		}
	}
	var buf bytes.Buffer
	if err := m.StreamZip(context.Background(), &buf, []string{filepath.Join(a, "照片"), zipFile}); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(r.File) != 5 {
		t.Fatalf("stream: %v", err)
	}

	// Split into parts by another program.
	whole, _ := os.ReadFile(zipFile)
	third := len(whole)/3 + 1
	write(t, filepath.Join(a, "p.zip.001"), string(whole[:third]))
	write(t, filepath.Join(a, "p.zip.002"), string(whole[third:2*third]))
	last := filepath.Join(a, "p.zip.003")
	write(t, last, string(whole[2*third:]))
	parts := JobRequest{Kind: "extract", Items: items("", filepath.Join(a, "p.zip.001")), Dest: b}
	if s := runJob(t, m, parts, Guard{}); s.State != "done" || read(t, filepath.Join(b, "p", "照片", "big.bin")) != string(big) {
		t.Errorf("%+v", s)
	}
	_ = os.Remove(last)
	if s := runJob(t, m, parts, Guard{}); s.State != "error" || !strings.Contains(s.Error, errDamaged.Error()) {
		t.Errorf("missing part: %+v", s)
	}
	noTemps(t, a)
	noTemps(t, b)
}

func makeTar(t *testing.T, headers ...tar.Header) string {
	t.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	for _, h := range headers {
		if h.Typeflag == tar.TypeReg {
			h.Size = 4
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			_, _ = io.WriteString(w, "data")
		}
	}
	_ = w.Close()
	_ = z.Close()
	return buf.String()
}

func TestExtractTar(t *testing.T) {
	m, a, b := twoRoots(t)
	write(t, filepath.Join(a, "x.tar.gz"), makeTar(t,
		tar.Header{Name: "./bin/run", Typeflag: tar.TypeReg, Mode: 0o755},
		tar.Header{Name: "hard", Typeflag: tar.TypeLink, Linkname: "bin/run"},
		tar.Header{Name: "pipe", Typeflag: tar.TypeFifo},
		tar.Header{Name: "away", Typeflag: tar.TypeSymlink, Linkname: "../../etc"},
		tar.Header{Name: "root", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
	))
	s := runJob(t, m, JobRequest{Kind: "extract", Items: items("", filepath.Join(a, "x.tar.gz")), Dest: b}, Guard{})
	if s.State != "done" || s.Skipped != 3 || s.Result != "x" {
		t.Errorf("%+v", s)
	}
	if read(t, filepath.Join(b, "x", "bin", "run")) != "data" || read(t, filepath.Join(b, "x", "hard")) != "data" || exists(filepath.Join(b, "x", "away")) {
		t.Error("wrong contents")
	}
}

func TestExtractRefusesBadArchives(t *testing.T) {
	m, a, b := twoRoots(t)
	var flagged bytes.Buffer
	w := zip.NewWriter(&flagged)
	if _, err := w.CreateRaw(&zip.FileHeader{Name: "x", Flags: 1}); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	for name, c := range map[string]struct {
		content string
		want    error
	}{
		"up.tgz":     {makeTar(t, tar.Header{Name: "a/../../evil", Typeflag: tar.TypeReg}), errUnsafe},
		"win.tgz":    {makeTar(t, tar.Header{Name: `..\evil`, Typeflag: tar.TypeReg}), errUnsafe},
		"cut.tgz":    {makeTar(t, tar.Header{Name: "a", Typeflag: tar.TypeReg})[:60], errDamaged},
		"secret.zip": {flagged.String(), errPassword},
		"not.zip":    {"hello", errDamaged},
		"not.7z":     {"hello", errDamaged},
		"not.rar":    {"hello", errDamaged},
		"not.tar.xz": {"hello", errDamaged},
		"empty.tgz":  {makeTar(t), errors.New("the archive is empty")},
	} {
		write(t, filepath.Join(a, name), c.content)
		s := runJob(t, m, JobRequest{Kind: "extract", Items: items("", filepath.Join(a, name)), Dest: b}, Guard{})
		if s.State != "error" || !strings.Contains(s.Error, c.want.Error()) {
			t.Errorf("%s: %+v", name, s)
		}
	}
	if list, _ := os.ReadDir(b); len(list) != 0 {
		t.Errorf("left behind: %v", list)
	}
	if exists(filepath.Join(filepath.Dir(b), "evil")) {
		t.Error("wrote outside")
	}
}

func TestArchiveNames(t *testing.T) {
	for name, want := range map[string]string{
		"a.zip": "a", "A.ZIP": "A", "a.tar.gz": "a", "a.b.tgz": "a.b", "a.7z.001": "a", "a.part1.rar": "a", "a.part01.rar": "a",
		"a.party.rar": "a.party", "a.gz": "", ".zip": "", "zip": "", "a.zip.002": "", "a.txt": "",
	} {
		if _, got, _ := archiveType(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	gbk, _ := simplifiedchinese.GBK.NewEncoder().String("照片/中文.txt")
	if got, err := clean(gbk); got != "照片/中文.txt" || err != nil {
		t.Errorf("GBK: %q, %v", got, err)
	}
	for in, want := range map[string]string{"/a//./b": "a/b", `dir\f`: "dir/f", "__MACOSX/x": "", "./": ""} {
		if got, err := clean(in); got != want || err != nil {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
}

// Archives made by other programs: YRM_ARCHIVES=<folder> go test -run RealArchives -v
func TestRealArchives(t *testing.T) {
	src := os.Getenv("YRM_ARCHIVES")
	if src == "" {
		t.Skip("YRM_ARCHIVES is not set")
	}
	src, _ = filepath.EvalSymlinks(src)
	_, out := setup(t)
	m := &Manager{Roots: []string{src, out}}
	list, _ := os.ReadDir(src)
	for _, e := range list {
		if _, _, ok := archiveType(e.Name()); !ok || e.IsDir() {
			continue
		}
		s := runJob(t, m, JobRequest{Kind: "extract", Items: items("", filepath.Join(src, e.Name())), Dest: out}, Guard{})
		t.Logf("%-40s %s %s %d/%d skipped %d %s", e.Name(), s.State, s.Result, s.Done, s.Total, s.Skipped, s.Error)
		if s.State == "done" {
			_ = filepath.Walk(filepath.Join(out, s.Result), func(p string, i os.FileInfo, _ error) error {
				rel, _ := filepath.Rel(out, p)
				t.Logf("      %s %d", rel, i.Size())
				return nil
			})
		}
	}
	noTemps(t, out)
}

func testJob(m *Manager, dest string) *job {
	ctx, cancel := context.WithCancel(context.Background())
	return &job{m: m, ctx: ctx, cancel: cancel, dest: dest}
}
