package files

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MaxFound is where a search stops.
const MaxFound = 500

// Found is one search result.
type Found struct {
	Entry
	Parent   string `json:"parent"`
	Writable bool   `json:"writable"` // the folder it is in accepts new items
}

// Search looks for names containing every word of query, in dir and everything below it.
// Close folders come first. It reports whether there was more than MaxFound.
func (m *Manager) Search(ctx context.Context, dir, query string, g Guard, found func(Found)) (more bool, err error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return false, nil
	}
	root, rel, err := m.open(dir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	dir = filepath.Clean(dir)
	type folder struct{ path, rel string }
	count := 0
	for queue := []folder{{dir, rel}}; len(queue) > 0; queue = queue[1:] {
		at := queue[0]
		if err := ctx.Err(); err != nil {
			return false, err
		}
		items, err := readDir(root, at.rel)
		if err != nil {
			if at.path == dir {
				return false, err
			}
			continue // unreadable or removed meanwhile
		}
		writable := m.Writable(at.path, g)
		for _, it := range items {
			if it.IsDir() { // links are not followed: they could lead in circles
				queue = append(queue, folder{filepath.Join(at.path, it.Name()), filepath.Join(at.rel, it.Name())})
			}
			if !hasWords(strings.ToLower(it.Name()), words) {
				continue
			}
			e, ok := m.entry(root, at.path, at.rel, it, g)
			if !ok {
				continue
			}
			if count == MaxFound {
				return true, nil
			}
			count++
			found(Found{Entry: e, Parent: at.path, Writable: writable})
		}
	}
	return false, nil
}

func hasWords(name string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(name, w) {
			return false
		}
	}
	return true
}

func readDir(root *os.Root, rel string) ([]fs.DirEntry, error) {
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

// IsDir reports whether path is a folder inside the allowed ones.
func (m *Manager) IsDir(path string) bool {
	root, rel, err := m.open(path)
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Stat(rel)
	return err == nil && info.IsDir()
}
