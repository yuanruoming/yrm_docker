package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Problem is what compose says about a file that has not been saved yet.
type Problem struct {
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"` // 1-based, 0 when unknown
}

// Check runs content through `docker compose config` without writing it to the project.
// env holds .env lines that would be saved with it. A nil problem means the file is fine.
func (m *Manager) Check(ctx context.Context, dir, content, env string) (*Problem, error) {
	if !m.IsAllowedPath(dir) {
		return nil, fmt.Errorf("path outside allowed stack roots")
	}
	args := []string{"compose", "-f", "-", "--project-directory", dir}
	envFile := filepath.Join(dir, ".env")
	newEnv := strings.TrimSpace(env) != ""
	if newEnv {
		tmp, err := os.CreateTemp("", "yrm-env-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString(env)
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		args = append(args, "--env-file", tmp.Name())
		// Last one wins, as in AddEnv: values already in .env are kept.
		if _, err := os.Stat(envFile); err == nil {
			args = append(args, "--env-file", envFile)
		}
	}
	cmd := exec.CommandContext(ctx, "docker", append(args, "config", "--quiet")...)
	cmd.Stdin = strings.NewReader(content)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return nil, nil
	}
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) {
		return nil, fmt.Errorf("could not run docker compose: %w", err)
	}
	// `env_file: .env` of a new project: the file is written together with the YAML.
	if newEnv && strings.Contains(stderr.String(), "env file "+envFile+" not found") {
		return nil, nil
	}
	return explain(stderr.String(), content), nil
}

var (
	noiseRE      = regexp.MustCompile(`^(?:failed to parse -: |validating -: |yaml: construct errors: line \d+: )+|: invalid compose project$`)
	lineRE       = regexp.MustCompile(`^(?:yaml: )?line (\d+): `)
	notAllowedRE = regexp.MustCompile(`^(\S+) false schema$`)
	extraRE      = regexp.MustCompile(`^(?:(\S+) )?additional properties '([^']+)'.* not allowed$`)
	pathRE       = regexp.MustCompile(`^(?:error while interpolating )?([\w-]+(?:\.[\w-]+)+)`)
	serviceRE    = regexp.MustCompile(`^service "([^"]+)"`)
)

// explain turns compose's output into one readable message and finds the line it is about.
func explain(output, content string) *Problem {
	var lines []string
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.Contains(l, "level=warning") {
			lines = append(lines, l)
		}
	}
	msg := strings.TrimSpace(noiseRE.ReplaceAllString(strings.Join(lines, "\n"), ""))
	if msg == "" {
		return &Problem{Message: "docker compose rejected this file"}
	}
	if mm := lineRE.FindStringSubmatch(msg); mm != nil {
		line, _ := strconv.Atoi(mm[1])
		return &Problem{Message: msg[len(mm[0]):], Line: line}
	}
	path := ""
	if mm := notAllowedRE.FindStringSubmatch(msg); mm != nil {
		path = mm[1]
	} else if mm := extraRE.FindStringSubmatch(msg); mm != nil {
		path = strings.TrimPrefix(mm[1]+"."+mm[2], ".")
	}
	if path != "" {
		i := strings.LastIndex(path, ".")
		where := "at the top level"
		if i > 0 {
			where = "directly under " + path[:i]
		}
		return &Problem{Message: fmt.Sprintf("%q is not allowed %s", path[i+1:], where), Line: keyLine(content, path)}
	}
	p := &Problem{Message: msg}
	if mm := pathRE.FindStringSubmatch(msg); mm != nil {
		p.Line = keyLine(content, mm[1])
	} else if mm := serviceRE.FindStringSubmatch(msg); mm != nil {
		p.Line = keyLine(content, "services."+mm[1])
	}
	return p
}

// keyLine finds the line of a dotted path such as services.web.ports, or 0.
func keyLine(content, path string) int {
	lines := strings.Split(content, "\n")
	at, indent := -1, -1
	for _, key := range strings.Split(path, ".") {
		found := false
		for i := at + 1; i < len(lines); i++ {
			text := strings.TrimSpace(lines[i])
			if text == "" || text[0] == '#' {
				continue
			}
			in := len(lines[i]) - len(strings.TrimLeft(lines[i], " "))
			if in <= indent && text[0] != '-' {
				break // left the parent block
			}
			if strings.HasPrefix(text, key+":") || strings.HasPrefix(text, `"`+key+`":`) {
				at, indent, found = i, in, true
				break
			}
		}
		if !found {
			break // list positions and the like: the parent is close enough
		}
	}
	return at + 1
}
