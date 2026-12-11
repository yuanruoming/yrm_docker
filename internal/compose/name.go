package compose

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ProjectName returns the name docker compose gives the project in dir when run
// without -p: COMPOSE_PROJECT_NAME from .env, else the file's top-level name:, else
// the folder name. Containers are matched to scanned folders by this name, so it has
// to agree with the com.docker.compose.project label compose writes.
func ProjectName(dir, file string) string {
	env := readEnvValues(filepath.Join(dir, ".env"))
	if n := normalizeProjectName(env["COMPOSE_PROJECT_NAME"]); n != "" {
		return n
	}
	if b, err := os.ReadFile(filepath.Join(dir, file)); err == nil {
		if n := normalizeProjectName(expandVars(topLevelName(string(b)), env)); n != "" {
			return n
		}
	}
	return normalizeProjectName(filepath.Base(dir))
}

var invalidNameChars = regexp.MustCompile(`[^a-z0-9_-]`)

// normalizeProjectName follows compose: lowercase, drop other characters, and no
// leading "_" or "-".
func normalizeProjectName(s string) string {
	s = invalidNameChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "")
	return strings.TrimLeft(s, "_-")
}

var topNameRE = regexp.MustCompile(`(?m)^name[ \t]*:[ \t]*(.*?)[ \t]*\r?$`)

func topLevelName(yaml string) string {
	m := topNameRE.FindStringSubmatch(yaml)
	if m == nil {
		return ""
	}
	return unquote(m[1])
}

// unquote strips YAML / dotenv quotes, or a trailing " # comment" from a plain value.
func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') {
		if end := strings.IndexByte(v[1:], v[0]); end >= 0 {
			return v[1 : end+1]
		}
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

var envLineRE = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)$`)

func readEnvValues(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if m := envLineRE.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			out[m[1]] = unquote(m[2])
		}
	}
	return out
}

var varRE = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?-([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// expandVars resolves ${VAR}, ${VAR:-default}, ${VAR-default} and $VAR from .env.
func expandVars(s string, env map[string]string) string {
	return varRE.ReplaceAllStringFunc(s, func(match string) string {
		m := varRE.FindStringSubmatch(match)
		name, def := m[1], m[2]
		if name == "" {
			name = m[3]
		}
		if v := env[name]; v != "" {
			return v
		}
		return def
	})
}
