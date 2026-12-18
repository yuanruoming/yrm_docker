package notify

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	excerptLines = 10
	excerptWidth = 200  // characters per line
	excerptSize  = 3000 // Telegram takes 4096 for the whole message
	hidden       = "•••"
)

var (
	ansi = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])`)

	secretName = `(?:password|passwd|passphrase|pwd|[_-]pass\b|secret|token|credential|api[_-]?key|access[_-]?key|private[_-]?key|encryption[_-]?key)`
	// A quoted value, an escaped-quoted one (JSON inside JSON), or everything up to the next space.
	secretValue = `(?:\\"(?:[^"\\])*\\"|"(?:\\.|[^"\\])*"|'[^']*'|\S+)`

	// What to hide, and what to leave in its place.
	secrets = []struct {
		find *regexp.Regexp
		put  string
	}{
		{regexp.MustCompile(`(?i)(authorization\\?["']?\s*[:=]\s*).+`), "${1}" + hidden},
		{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[\w.~+/=-]{8,}`), "${1} " + hidden},
		{regexp.MustCompile(`([a-zA-Z][\w+.-]*://[^\s:/@]*):[^\s/]+@`), "${1}:" + hidden + "@"},
		{regexp.MustCompile(`(?i)([\w.-]*` + secretName + `[\w.-]*\\?["']?\s*[:=]\s*)` + secretValue), "${1}" + hidden},
		{regexp.MustCompile(`(?i)(--?[\w-]*` + secretName + `[\w-]*\s+)` + secretValue), "${1}" + hidden},
		// Values that give themselves away: JWT, Telegram, GitHub, OpenAI-style and AWS keys, lines of a PEM key.
		{regexp.MustCompile(`\beyJ[\w-]+\.[\w-]+(?:\.[\w-]*)?`), hidden},
		{regexp.MustCompile(`\b\d{8,}:[\w-]{30,}`), hidden},
		{regexp.MustCompile(`\b(?:gh[a-z]_|github_pat_|sk-|AKIA)[\w-]{12,}`), hidden},
		{regexp.MustCompile(`^\s*[A-Za-z0-9+/]{60,}={0,2}\s*$`), hidden},
	}
)

func hideSecrets(line string) string {
	for _, s := range secrets {
		line = s.find.ReplaceAllString(line, s.put)
	}
	return line
}

// Excerpt turns the end of a container log into what is sent along: the last lines,
// without colors, shortened, and with passwords and tokens hidden where they can be recognized.
func Excerpt(raw string) string {
	var lines []string
	size := 0
	all := strings.Split(raw, "\n")
	for i := len(all) - 1; i >= 0 && len(lines) < excerptLines; i-- {
		line := ansi.ReplaceAllString(strings.ToValidUTF8(all[i], "�"), "")
		line = strings.Map(func(r rune) rune {
			if r == '\t' {
				return ' '
			}
			if r < ' ' || r == 0x7f {
				return -1
			}
			return r
		}, line)
		line = strings.TrimRight(line, " ")
		if line == "" {
			continue
		}
		// Before shortening: a value cut in half would no longer be recognized.
		line = hideSecrets(line)
		if utf8.RuneCountInString(line) > excerptWidth {
			line = string([]rune(line)[:excerptWidth-1]) + "…"
		}
		size += utf16Len(line) + 1
		if size > excerptSize {
			break
		}
		lines = append([]string{line}, lines...)
	}
	return strings.Join(lines, "\n")
}

// utf16Len: Telegram counts text in UTF-16 units.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n
}
