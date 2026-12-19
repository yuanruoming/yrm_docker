package db

import "testing"

// An apps table from v1.2 gets the new column, and every app keeps opening in a new tab,
// also one that used to replace the panel's own page (open_new_tab = 0).
func TestBuiltInWindowColumnIsAdded(t *testing.T) {
	dir := t.TempDir()
	old, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`ALTER TABLE apps DROP COLUMN built_in_window`,
		`INSERT INTO apps(name, url, open_new_tab) VALUES('Kuma', 'http://x:3001', 0)`,
	} {
		if _, err := old.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	for range 2 { // the second start finds the column already there
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		apps, err := s.ListApps()
		if err != nil || len(apps) != 1 {
			t.Fatalf("apps = %v, %v", apps, err)
		}
		if apps[0].BuiltInWindow {
			t.Error("an existing app must keep opening in a new tab")
		}
		apps[0].BuiltInWindow = true
		if err := s.UpdateApp(apps[0]); err != nil {
			t.Fatal(err)
		}
		if apps, _ = s.ListApps(); !apps[0].BuiltInWindow {
			t.Error("the choice was not saved")
		}
		apps[0].BuiltInWindow = false
		_ = s.UpdateApp(apps[0])
		s.Close()
	}
}
