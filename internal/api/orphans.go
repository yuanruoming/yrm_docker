package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"yrm_docker/internal/compose"
	"yrm_docker/internal/docker"
)

// orphans returns the containers of the project whose service is not in the compose file.
// mine were made from this file. others only have the same project name, such as those of a
// second folder with the same `name:`.
func (s *Server) orphans(ctx context.Context, dir, filename string) (project string, mine, others []docker.ContainerSummary, err error) {
	if filename == "" {
		filename, _ = compose.FindComposeFile(dir)
	}
	project, services, err := s.compose.Services(ctx, dir, filename)
	if err != nil {
		return "", nil, nil, err
	}
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return "", nil, nil, err
	}
	for _, c := range list {
		if c.ComposeProject != project || slices.Contains(services, c.ComposeService) {
			continue
		}
		if madeFrom(c, dir, filename) {
			mine = append(mine, c)
		} else {
			others = append(others, c)
		}
	}
	return project, mine, others, nil
}

// madeFrom reports whether c was made from this compose file alone, or from one that had
// another name in the same folder.
func madeFrom(c docker.ContainerSummary, dir, filename string) bool {
	dir = filepath.Clean(dir)
	if c.ComposeWorkingDir == "" || filepath.Clean(c.ComposeWorkingDir) != dir {
		return false
	}
	for _, file := range strings.Split(c.ComposeConfigFiles, ",") {
		if !filepath.IsAbs(file) {
			file = filepath.Join(dir, file)
		}
		if filepath.Clean(file) == filepath.Join(dir, filename) {
			continue
		}
		if filepath.Dir(file) != dir {
			return false
		}
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			return false // the service may be in there
		}
	}
	return true
}

// runProject runs up, build or down for a whole project, and removes the containers of the
// services that were taken out of the compose file. Not with --remove-orphans: that goes by
// the project name alone, and it creates the new containers at the same time, so a renamed
// service with the same container_name or port fails.
func (s *Server) runProject(ctx context.Context, dir, filename, action string, out io.Writer) error {
	down := strings.HasPrefix(action, "down")
	project, mine, others, err := s.orphans(ctx, dir, filename)
	if err != nil && down {
		return err // better nothing than a container that stays behind without its project
	}
	if len(mine) > 0 && !down {
		// First everything that can fail without touching what runs now.
		prepare := []string{"pull-missing"}
		if action == "build" {
			prepare = append(prepare, "build-images")
		}
		for _, step := range prepare {
			if err := s.compose.RunCompose(ctx, dir, filename, step, nil, out); err != nil {
				return err
			}
		}
	}
	volumes := action == "down-volumes"
	for _, c := range mine {
		_ = s.docker.ContainerAction(ctx, c.ID, "stop") // remove also works on a running one
		remove := func() error { return s.docker.ContainerAction(ctx, c.ID, "remove") }
		if volumes {
			remove = func() error { return s.docker.RemoveWithVolumes(ctx, c.ID) }
		}
		if err := remove(); err != nil {
			return fmt.Errorf("%s could not be removed: %w", c.Name, err)
		}
		_, _ = fmt.Fprintf(out, "Removed %s: not in the YAML\n", c.Name)
	}
	for _, c := range others {
		_, _ = fmt.Fprintf(out, "Kept %s: made from %s\n", c.Name, c.ComposeConfigFiles)
	}
	if err := s.compose.RunCompose(ctx, dir, filename, action, nil, out); err != nil || !volumes {
		return err
	}
	return s.removeVolumes(ctx, dir, project, len(others) > 0, out)
}

// removeVolumes removes the volumes of a project that `down --volumes` left: compose only
// looks at those a service still uses. They do not say which folder they came from, so they
// stay when another project may need them. shared: another one has the same name.
func (s *Server) removeVolumes(ctx context.Context, dir, project string, shared bool, out io.Writer) error {
	volumes, err := s.docker.Volumes(ctx)
	if err != nil {
		return err
	}
	projects, err := s.compose.ScanProjects()
	if err != nil {
		return err
	}
	texts := map[string]string{} // what each project says, by folder
	for _, p := range projects {
		if p.Dir != dir && p.Name == project {
			shared = true
		}
		for _, file := range []string{p.File, ".env"} {
			b, err := os.ReadFile(filepath.Join(p.Dir, file))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			texts[p.Dir] += string(b) + "\n"
		}
	}
	if !externalRE.MatchString(texts[dir]) {
		delete(texts, dir) // it only names its own volumes
	}
	for _, name := range slices.Sorted(maps.Keys(volumes)) {
		if volumes[name] != project {
			continue
		}
		why := ""
		if shared {
			why = "another project has the same name"
		}
		named := regexp.MustCompile(`(^|[^\w.-])` + regexp.QuoteMeta(name) + `($|[^\w.-])`)
		for _, folder := range slices.Sorted(maps.Keys(texts)) {
			if why == "" && named.MatchString(texts[folder]) {
				why = "named in " + folder
			}
		}
		if why == "" {
			if err := s.docker.RemoveVolume(ctx, name); err != nil { // such as one in use
				why = err.Error()
			}
		}
		if why != "" {
			_, _ = fmt.Fprintf(out, "Kept volume %s: %s\n", name, why)
			continue
		}
		_, _ = fmt.Fprintf(out, "Removed volume %s\n", name)
	}
	return nil
}

var externalRE = regexp.MustCompile(`\bexternal["']?\s*:`)
