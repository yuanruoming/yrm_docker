package compose

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"yrm_docker/internal/files"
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
	// Finished containers did their job and ended normally; they are part of Total.
	Finished int `json:"finished,omitempty"`
	// Self marks the project that contains the yrm_docker container itself.
	Self bool `json:"self,omitempty"`
	// ConfigFiles is the host-side compose file path (from container labels);
	// shown for external projects whose directory is not mounted.
	ConfigFiles string `json:"configFiles,omitempty"`
}

// SetCounts fills in the numbers and the status that follows from them.
func (p *Project) SetCounts(running, finished, total int) {
	p.Running, p.Finished, p.Total = running, finished, total
	switch {
	case running == 0:
		p.Status = "stopped"
	case running+finished == total:
		p.Status = "running"
	default:
		p.Status = "partial"
	}
}

// SortForList orders by name, external projects after the others. The panel's own
// project comes last: it can only be updated, so it is rarely needed.
func SortForList(projects []Project) {
	rank := func(p Project) int {
		switch {
		case p.Self:
			return 2
		case p.Dir == "":
			return 1
		}
		return 0
	}
	sort.SliceStable(projects, func(i, j int) bool {
		a, b := projects[i], projects[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		return a.Name < b.Name
	})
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

// CheckRemovable says why a project folder may not be deleted: it must sit inside a
// stack root, never be a root itself, and have no other disk mounted in it.
func (m *Manager) CheckRemovable(dir string) error {
	cleaned := filepath.Clean(dir)
	if !m.IsAllowedPath(cleaned) {
		return fmt.Errorf("path outside allowed stack roots")
	}
	resolved := resolveExisting(cleaned)
	for _, root := range m.Roots {
		r := filepath.Clean(root)
		if cleaned == r || resolved == resolveExisting(r) {
			return fmt.Errorf("refusing to delete a stack root")
		}
	}
	if _, ok := FindComposeFile(cleaned); !ok {
		return fmt.Errorf("no compose file found in %s", cleaned)
	}
	return files.CheckMounts(cleaned)
}

// RemoveProjectDir deletes a project folder.
func (m *Manager) RemoveProjectDir(dir string) error {
	if err := m.CheckRemovable(dir); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Clean(dir))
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

// IsComposeFile reports whether name is one of the standard compose file names.
func IsComposeFile(name string) bool { return slices.Contains(composeFilenames, name) }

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
						Name:   ProjectName(sub, file),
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
						Name:   ProjectName(deep, file),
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
	if err := files.ReplaceFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		return "", err
	}
	return filename, nil
}

var serviceNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (m *Manager) resolveFile(dir, filename string) (string, error) {
	if !m.IsAllowedPath(dir) {
		return "", fmt.Errorf("path outside allowed stack roots")
	}
	if filename == "" {
		var ok bool
		filename, ok = FindComposeFile(dir)
		if !ok {
			return "", fmt.Errorf("no compose file found in %s", dir)
		}
	}
	// Only the standard names, which -f resolves inside dir: anything else could
	// point compose at a file outside the stack roots.
	for _, allowed := range composeFilenames {
		if filename == allowed {
			return filename, nil
		}
	}
	return "", fmt.Errorf("unsupported compose file name %q", filename)
}

// ConfigHashes returns the config hash compose would give each service now
// (`docker compose config --hash "*"`). A running container whose
// com.docker.compose.config-hash label differs has unapplied changes.
func (m *Manager) ConfigHashes(ctx context.Context, dir, filename string) (map[string]string, error) {
	filename, err := m.resolveFile(dir, filename)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", filename, "config", "--hash", "*")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	hashes := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 {
			hashes[f[0]] = f[1]
		}
	}
	return hashes, nil
}

// Services returns the project name compose uses and every service of the file, also those
// of a profile that is off: compose leaves the containers of those alone.
func (m *Manager) Services(ctx context.Context, dir, filename string) (project string, services []string, err error) {
	filename, err = m.resolveFile(dir, filename)
	if err != nil {
		return "", nil, err
	}
	// A profile that is off may name an env_file that does not exist.
	cmd := exec.CommandContext(ctx, "docker", "compose", "--profile", "*", "-f", filename, "config", "--no-env-resolution", "--format", "json")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", nil, fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr)))
		}
		return "", nil, err
	}
	var c struct {
		Name     string                     `json:"name"`
		Services map[string]json.RawMessage `json:"services"`
	}
	if err := json.Unmarshal(out, &c); err != nil {
		return "", nil, err
	}
	if c.Name == "" {
		return "", nil, errors.New("compose did not say the project name")
	}
	return c.Name, slices.Sorted(maps.Keys(c.Services)), nil
}

// ContainerNames returns the names compose would give the project's containers.
func (m *Manager) ContainerNames(ctx context.Context, dir string) ([]string, error) {
	filename, err := m.resolveFile(dir, "")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", filename, "config", "--format", "json")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return containerNames(out)
}

// Volume is one volume or bind mount in a compose file.
type Volume struct {
	Source string // absolute host path or volume name
	Dest   string
}

// Volumes returns what the services mount, for projects without containers to ask.
func (m *Manager) Volumes(ctx context.Context, dir string) ([]Volume, error) {
	filename, err := m.resolveFile(dir, "")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", filename, "config", "--format", "json")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return volumes(out)
}

func volumes(config []byte) ([]Volume, error) {
	var c struct {
		Services map[string]struct {
			Volumes []struct {
				Type   string `json:"type"`
				Source string `json:"source"`
				Target string `json:"target"`
			} `json:"volumes"`
		} `json:"services"`
		Volumes map[string]struct {
			Name string `json:"name"`
		} `json:"volumes"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	var list []Volume
	for _, s := range c.Services {
		for _, v := range s.Volumes {
			switch {
			case v.Type == "bind":
				list = append(list, Volume{Source: v.Source, Dest: v.Target})
			case v.Type == "volume" && c.Volumes[v.Source].Name != "":
				list = append(list, Volume{Source: c.Volumes[v.Source].Name, Dest: v.Target})
			}
		}
	}
	slices.SortFunc(list, func(a, b Volume) int { return strings.Compare(a.Source, b.Source) })
	return list, nil
}

func containerNames(config []byte) ([]string, error) {
	var c struct {
		Name     string `json:"name"`
		Services map[string]struct {
			ContainerName string `json:"container_name"`
		} `json:"services"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	names := []string{}
	for service, s := range c.Services {
		if s.ContainerName != "" {
			names = append(names, s.ContainerName)
		} else {
			names = append(names, c.Name+"-"+service+"-1")
		}
	}
	slices.Sort(names)
	return names, nil
}

var (
	versionOnce sync.Once
	version     string
)

// Version is the bundled docker compose version ("5.8.1"), or "" if unknown.
func Version(ctx context.Context) string {
	versionOnce.Do(func() {
		out, err := exec.CommandContext(ctx, "docker", "compose", "version", "--short").Output()
		if err == nil {
			version = strings.TrimPrefix(strings.TrimSpace(string(out)), "v")
		}
	})
	return version
}

// RunCompose streams docker compose command output line-by-line to w.
// services optionally limits up / stop / restart to some services.
func (m *Manager) RunCompose(ctx context.Context, dir, filename, action string, services []string, w io.Writer) error {
	filename, err := m.resolveFile(dir, filename)
	if err != nil {
		return err
	}
	for _, s := range services {
		if !serviceNameRe.MatchString(s) {
			return fmt.Errorf("invalid service name: %s", s)
		}
	}

	var args []string
	switch action {
	case "up":
		args = []string{"compose", "-f", filename, "up", "-d"}
	case "build":
		// Rebuild images that have a build: section and recreate every container.
		args = []string{"compose", "-f", filename, "up", "-d", "--build", "--force-recreate"}
	case "start":
		args = []string{"compose", "-f", filename, "start"}
	case "stop":
		args = []string{"compose", "-f", filename, "stop"}
	case "restart":
		args = []string{"compose", "-f", filename, "restart"}
	// Every profile, or the containers of one that was turned off stay behind.
	case "down":
		args = []string{"compose", "--profile", "*", "-f", filename, "down"}
	case "down-volumes":
		args = []string{"compose", "--profile", "*", "-f", filename, "down", "--volumes"}
	case "pull":
		args = []string{"compose", "-f", filename, "pull"}
	case "pull-missing": // what `up` would download first
		args = []string{"compose", "-f", filename, "pull", "--policy", "missing", "--ignore-buildable"}
	case "build-images":
		args = []string{"compose", "-f", filename, "build"}
	case "pull-update":
		// Skip services that are built locally instead of failing on them.
		args = []string{"compose", "-f", filename, "pull", "--ignore-buildable"}
	default:
		return fmt.Errorf("unsupported compose action: %s", action)
	}
	if len(services) > 0 {
		switch action {
		case "up", "start", "stop", "restart":
			args = append(args, services...)
		default:
			return fmt.Errorf("%s cannot target single services", action)
		}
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

// ReadEnv returns the project's .env (empty, exists=false when there is none yet).
func (m *Manager) ReadEnv(dir string) (content string, exists bool, err error) {
	if !m.IsAllowedPath(dir) {
		return "", false, fmt.Errorf("path outside allowed stack roots")
	}
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(b), true, nil
}

// SaveEnv writes the project's .env next to its compose file. Compose reads it on the
// next up / build; nothing is restarted here.
func (m *Manager) SaveEnv(dir, content string) error {
	if !m.IsAllowedPath(dir) {
		return fmt.Errorf("path outside allowed stack roots")
	}
	if _, ok := FindComposeFile(dir); !ok {
		return fmt.Errorf("no compose file found in %s", dir)
	}
	return files.ReplaceFile(filepath.Join(dir, ".env"), []byte(content), 0o644)
}

var envKeyRE = regexp.MustCompile(`(?m)^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=`)

// AddEnv writes the variables entered while creating a project. An existing .env is
// kept: only lines whose variable it does not define yet are appended.
func (m *Manager) AddEnv(dir, content string) error {
	existing, exists, err := m.ReadEnv(dir)
	if err != nil {
		return err
	}
	if !exists {
		return m.SaveEnv(dir, content)
	}
	have := map[string]bool{}
	for _, mm := range envKeyRE.FindAllStringSubmatch(existing, -1) {
		have[mm[1]] = true
	}
	var add []string
	for _, line := range strings.Split(content, "\n") {
		mm := envKeyRE.FindStringSubmatch(line)
		if mm != nil && !have[mm[1]] {
			add = append(add, line)
		}
	}
	if len(add) == 0 {
		return nil
	}
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return m.SaveEnv(dir, existing+strings.Join(add, "\n")+"\n")
}
