package compose

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var composeFilenames = []string{"docker-compose.yaml", "compose.yaml", "docker-compose.yml", "compose.yml"}

// Project represents a discovered Docker Compose stack directory.
type Project struct {
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	File    string `json:"file"`
	Status  string `json:"status"` // running | partial | stopped
	Running int    `json:"running"`
	Total   int    `json:"total"`
	// Self marks the project that contains the yrm_home container itself.
	Self bool `json:"self,omitempty"`
	// ConfigFiles is the host-side compose file path (from container labels);
	// shown for external projects whose directory is not mounted.
	ConfigFiles string `json:"configFiles,omitempty"`
}

// DirEntry represents a subdirectory for the DSM-style folder browser.
type DirEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	HasCompose bool   `json:"hasCompose"`
}

// Manager handles Compose directory scanning, YAML file I/O, and docker compose CLI execution.
type Manager struct {
	Roots []string
}

// NewManager initializes a Compose Manager from STACK_ROOTS (comma-separated, default /docker).
func NewManager() *Manager {
	raw := os.Getenv("STACK_ROOTS")
	if strings.TrimSpace(raw) == "" {
		raw = "/docker"
	}
	var roots []string
	for _, part := range strings.Split(raw, ",") {
		p := filepath.Clean(strings.TrimSpace(part))
		if p != "" && p != "." {
			roots = append(roots, p)
		}
	}
	if len(roots) == 0 {
		roots = []string{"/docker"}
	}
	return &Manager{Roots: roots}
}

// IsAllowedPath checks whether target is inside one of the configured Roots, both
// lexically and after resolving symlinks (so a link inside a root cannot point outside).
func (m *Manager) IsAllowedPath(target string) bool {
	cleaned := filepath.Clean(target)
	resolved := resolveExisting(cleaned)
	for _, root := range m.Roots {
		r := filepath.Clean(root)
		if within(cleaned, r) && within(resolved, resolveExisting(r)) {
			return true
		}
	}
	return false
}

func within(path, root string) bool {
	if path == root {
		return true
	}
	prefix := root
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(path, prefix)
}

// resolveExisting resolves symlinks in the longest existing prefix of path and
// re-appends the parts that do not exist yet (e.g. a folder about to be created).
func resolveExisting(path string) string {
	rest := ""
	cur := path
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			if rest == "" {
				return real
			}
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return path
		}
		if rest == "" {
			rest = filepath.Base(cur)
		} else {
			rest = filepath.Join(filepath.Base(cur), rest)
		}
		cur = parent
	}
}

// Browse lists subdirectories under dir (must be inside Roots).
func (m *Manager) Browse(dir string) ([]DirEntry, error) {
	if !m.IsAllowedPath(dir) {
		return nil, fmt.Errorf("path outside allowed stack roots")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]DirEntry, 0)
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		_, has := FindComposeFile(full)
		out = append(out, DirEntry{
			Name:       e.Name(),
			Path:       full,
			HasCompose: has,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Mkdir creates a folder inside an allowed root.
func (m *Manager) Mkdir(dir string) error {
	if !m.IsAllowedPath(dir) {
		return fmt.Errorf("path outside allowed stack roots")
	}
	return os.MkdirAll(dir, 0o755)
}

// FindComposeFile returns the compose file name if one exists in dir.
func FindComposeFile(dir string) (string, bool) {
	for _, name := range composeFilenames {
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && !info.IsDir() {
			return name, true
		}
	}
	return "", false
}

// ScanProjects discovers compose projects up to 2 levels deep inside Roots.
func (m *Manager) ScanProjects() ([]Project, error) {
	seen := map[string]bool{}
	var out []Project

	for _, root := range m.Roots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			sub := filepath.Join(root, e.Name())
			if file, ok := FindComposeFile(sub); ok {
				if !seen[sub] {
					seen[sub] = true
					out = append(out, Project{
						Name:   strings.ToLower(e.Name()),
						Dir:    sub,
						File:   file,
						Status: "stopped",
					})
				}
				continue
			}
			// Check one level deeper (e.g. /docker/db/sqlserver)
			nested, err := os.ReadDir(sub)
			if err != nil {
				continue
			}
			for _, ne := range nested {
				if !ne.IsDir() || strings.HasPrefix(ne.Name(), ".") {
					continue
				}
				deep := filepath.Join(sub, ne.Name())
				if file, ok := FindComposeFile(deep); ok && !seen[deep] {
					seen[deep] = true
					out = append(out, Project{
						Name:   strings.ToLower(ne.Name()),
						Dir:    deep,
						File:   file,
						Status: "stopped",
					})
				}
			}
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ReadYAML reads the compose YAML file in dir.
func (m *Manager) ReadYAML(dir string) (filename string, content string, err error) {
	if !m.IsAllowedPath(dir) {
		return "", "", fmt.Errorf("path outside allowed stack roots")
	}
	file, ok := FindComposeFile(dir)
	if !ok {
		return "", "", fmt.Errorf("no compose file found in %s", dir)
	}
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return "", "", err
	}
	return file, string(b), nil
}

// SaveYAML writes content to dir/filename (creating dir if needed).
func (m *Manager) SaveYAML(dir, filename, content string) (string, error) {
	if !m.IsAllowedPath(dir) {
		return "", fmt.Errorf("path outside allowed stack roots")
	}
	if filename == "" {
		if existing, ok := FindComposeFile(dir); ok {
			filename = existing
		} else {
			filename = "docker-compose.yaml"
		}
	}
	filename = filepath.Base(filename)
	valid := false
	for _, allowed := range composeFilenames {
		if filename == allowed {
			valid = true
			break
		}
	}
	if !valid {
		filename = "docker-compose.yaml"
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		return "", err
	}
	return filename, nil
}

// RunCompose streams docker compose command output line-by-line to w.
func (m *Manager) RunCompose(ctx context.Context, dir, filename, action string, w io.Writer) error {
	if !m.IsAllowedPath(dir) {
		return fmt.Errorf("path outside allowed stack roots")
	}
	if filename == "" {
		var ok bool
		filename, ok = FindComposeFile(dir)
		if !ok {
			return fmt.Errorf("no compose file found in %s", dir)
		}
	}

	var args []string
	switch action {
	case "up":
		args = []string{"compose", "-f", filename, "up", "-d"}
	case "build":
		args = []string{"compose", "-f", filename, "up", "-d", "--build"}
	case "stop":
		args = []string{"compose", "-f", filename, "stop"}
	case "restart":
		args = []string{"compose", "-f", filename, "restart"}
	case "down":
		args = []string{"compose", "-f", filename, "down"}
	case "pull":
		args = []string{"compose", "-f", filename, "pull"}
	case "pull-update":
		// Skip services that are built locally instead of failing on them.
		args = []string{"compose", "-f", filename, "pull", "--ignore-buildable"}
	default:
		return fmt.Errorf("unsupported compose action: %s", action)
	}

	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = dir

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return err
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(pr)
		scanner.Buffer(make([]byte, 64*1024), 512*1024)
		for scanner.Scan() {
			_, _ = fmt.Fprintln(w, scanner.Text())
		}
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	<-done
	_ = pr.Close()
	return waitErr
}
