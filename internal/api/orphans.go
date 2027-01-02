package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"yrm_docker/internal/compose"
	"yrm_docker/internal/docker"
)

// orphans returns the containers of the project whose service is not in the compose file.
// mine were made from this file. others only have the same project name, such as those of a
// second folder with the same `name:`.
func (s *Server) orphans(ctx context.Context, dir, filename string) (mine, others []docker.ContainerSummary, err error) {
	if filename == "" {
		filename, _ = compose.FindComposeFile(dir)
	}
	project, services, err := s.compose.Services(ctx, dir, filename)
	if err != nil {
		return nil, nil, err
	}
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return nil, nil, err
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
	return mine, others, nil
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
	mine, others, err := s.orphans(ctx, dir, filename)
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
	for _, c := range mine {
		_ = s.docker.ContainerAction(ctx, c.ID, "stop") // remove also works on a running one
		if err := s.docker.ContainerAction(ctx, c.ID, "remove"); err != nil {
			return fmt.Errorf("%s could not be removed: %w", c.Name, err)
		}
		_, _ = fmt.Fprintf(out, "Removed %s: not in the YAML\n", c.Name)
	}
	for _, c := range others {
		_, _ = fmt.Fprintf(out, "Kept %s: made from %s\n", c.Name, c.ComposeConfigFiles)
	}
	return s.compose.RunCompose(ctx, dir, filename, action, nil, out)
}
