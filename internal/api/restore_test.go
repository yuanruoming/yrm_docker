package api

import (
	"path/filepath"
	"strings"
	"testing"

	"yrm_docker/internal/backup"
	"yrm_docker/internal/compose"
)

func TestLocate(t *testing.T) {
	p := &restorePlan{manifest: backup.Manifest{File: "compose.yml", Parts: []backup.Part{
		{Kind: "folder", Label: "data", Path: "project/data"},
		{Kind: "files", Path: "project"},
		{Kind: "volume", Source: "pg", Path: "volumes/pg"},
		{Kind: "mount", Source: "/data/a.conf", Path: "mounts/3/a.conf"},
	}}}
	for name, want := range map[string]struct {
		part int
		rel  string
	}{
		"project":             {configPart, "."},
		"project/compose.yml": {configPart, "compose.yml"},
		"project/.env":        {configPart, ".env"},
		"project/data":        {0, "."},
		"project/data/.env":   {0, ".env"},
		"project/database":    {1, "database"},
		"project/x/y":         {noPart, ""},
		"volumes/pg/base/1":   {2, "base/1"},
		"volumes/pg2/x":       {noPart, ""},
		"mounts/3/a.conf":     {3, "."},
		"other":               {noPart, ""},
	} {
		if part, rel := p.locate(name); part != want.part || rel != want.rel {
			t.Errorf("%s: %d %q", name, part, rel)
		}
	}
}

func TestCheckNewProject(t *testing.T) {
	s, stacks, data, g := backupServer(t)
	projects := []compose.Project{{Name: "web", Dir: g.Projects[0]}}
	for _, c := range []struct {
		dir, file string
		config    bool
		want      string
	}{
		{filepath.Join(stacks, "new"), "compose.yml", true, ""},
		{filepath.Join(stacks, "new"), "compose.yml", false, "no compose file"},
		{filepath.Join(stacks, "new"), "../x.yml", true, "not a place"},
		{filepath.Join(stacks, "web", "in"), "compose.yml", true, "not a place"},
		{stacks, "compose.yml", true, "not a place"},
		{filepath.Dir(stacks), "compose.yml", true, "not a place"},
		{filepath.Join(data, "x"), "compose.yml", true, "not a place"},
		{"new", "compose.yml", true, "not a place"},
	} {
		err := s.checkNewProject(backup.Manifest{Dir: c.dir, File: c.file, Config: c.config}, projects)
		if (c.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestWantedLeavesOutNestedFolders(t *testing.T) {
	p := &restorePlan{exists: true, parts: []restorePart{
		{ID: 0, Kind: "mount", target: filepath.FromSlash("/data/media")},
		{ID: 1, Kind: "mount", target: filepath.FromSlash("/data/media/tv")},
		{ID: 2, Kind: "volume", target: "pg", Problem: "gone"},
	}}
	if got := p.wanted([]int{0, 1}); len(got) != 1 || got[0].ID != 0 {
		t.Errorf("both: %+v", got)
	}
	if got := p.wanted([]int{1}); len(got) != 1 || got[0].ID != 1 {
		t.Errorf("inner only: %+v", got)
	}
	if p.check(false, []int{2}) == nil || p.check(false, nil) == nil || p.check(false, []int{7}) == nil {
		t.Error("something that cannot be restored was accepted")
	}
}
