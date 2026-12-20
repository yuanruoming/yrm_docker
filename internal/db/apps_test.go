package db

import (
	"strings"
	"testing"
)

func TestDockOrder(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ids := map[string]int64{}
	add := func(name string, pinned bool) {
		t.Helper()
		a, err := s.CreateApp(App{Name: name, URL: "http://x", Pinned: pinned})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = a.ID
	}
	check := func(step, want string) {
		t.Helper()
		apps, err := s.ListApps()
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, a := range apps {
			if a.Pinned {
				names = append(names, a.Name)
			}
		}
		if got := strings.Join(names, " "); got != want {
			t.Errorf("%s: Dock is %q, want %q", step, got, want)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	add("a", true)
	add("b", true)
	add("c", true)
	add("z", false)
	check("created", "a b c")
	must(s.SetDockOrder([]int64{ids["c"], ids["a"], ids["b"], ids["z"]}))
	check("sorted", "c a b")

	must(s.SetAppPinned(ids["z"], true))
	check("pinned last", "c a b z")
	must(s.SetAppPinned(ids["c"], true))
	check("pinned again: stays", "c a b z")
	must(s.SetAppPinned(ids["c"], false))
	must(s.UpdateApp(App{ID: ids["c"], Name: "c", URL: "http://x", Pinned: true}))
	check("pinned in Edit", "a b z c")
	must(s.UpdateApp(App{ID: ids["a"], Name: "a2", URL: "http://x", Pinned: true}))
	check("edited: stays", "a2 b z c")
}
