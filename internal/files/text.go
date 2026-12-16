package files

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// MaxText is the largest file that can be viewed or edited as text.
const MaxText = 2 << 20

var (
	ErrTooLarge = errors.New("this file is larger than 2 MB")
	ErrNotText  = errors.New("this file cannot be shown as text")
	ErrChanged  = errors.New("the file was changed by something else")
)

// Text is a file as shown in the editor: UTF-8 with "\n" line ends, whatever the file uses.
type Text struct {
	Content string `json:"content"`
	Version string `json:"version"` // of the bytes on disk, to notice other people's changes
	// Why it cannot be edited: "compose" (edited on the Compose page), "readonly", or "".
	Locked string `json:"locked"`
}

// ReadText returns a text file for viewing.
func (m *Manager) ReadText(path string, g Guard) (Text, error) {
	raw, err := m.readSmall(path)
	if err != nil {
		return Text{}, err
	}
	s, _, err := decodeText(raw)
	if err != nil {
		return Text{}, err
	}
	out := Text{Content: normalizeLines(s), Version: textVersion(raw)}
	switch checkEdit(path, g) {
	case nil:
	case ErrProtected:
		out.Locked = "compose"
	default:
		out.Locked = "readonly"
	}
	return out, nil
}

// SaveText writes content back, with the encoding and line ends the file already has, and
// returns the new version. Without force it fails when the file is not at version any more.
func (m *Manager) SaveText(path, content, version string, force bool, g Guard) (string, error) {
	if err := checkEdit(path, g); err != nil {
		return "", err
	}
	m.textMu.Lock()
	defer m.textMu.Unlock()
	old, err := m.readSmall(path)
	if err != nil {
		return "", err
	}
	if !force && textVersion(old) != version {
		return "", ErrChanged
	}
	before, enc, err := decodeText(old)
	if err != nil {
		return "", err
	}
	raw, err := enc.encode(restoreLines(content, before))
	if err != nil {
		return "", err
	}
	if len(raw) > MaxText {
		return "", ErrTooLarge
	}
	if bytes.Equal(raw, old) {
		return textVersion(old), nil
	}
	if grow := int64(len(raw) - len(old)); grow > 0 {
		if free := m.free(filepath.Dir(path)); free >= 0 && grow > free {
			return "", ErrNoSpace
		}
	}
	root, rel, err := m.open(path)
	if err != nil {
		return "", err
	}
	defer root.Close()
	// Written in place: a container that has this single file mounted would keep
	// reading the old one if it were replaced. This also keeps owner and permissions.
	f, err := root.OpenFile(rel, os.O_WRONLY, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := overwrite(f, raw); err != nil {
		_ = overwrite(f, old)
		return "", err
	}
	return textVersion(raw), nil
}

func overwrite(f *os.File, b []byte) error {
	if _, err := f.WriteAt(b, 0); err != nil {
		return err
	}
	if err := f.Truncate(int64(len(b))); err != nil {
		return err
	}
	return f.Sync()
}

func (m *Manager) readSmall(path string) ([]byte, error) {
	f, info, err := m.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info.Size() > MaxText {
		return nil, ErrTooLarge
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxText+1))
	if err == nil && len(b) > MaxText {
		err = ErrTooLarge // grew meanwhile
	}
	return b, err
}

func textVersion(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// checkEdit returns why the contents of path may not be changed here. Compose files and
// their .env belong to the Compose page, which checks them and shows what is not applied.
func checkEdit(path string, g Guard) error {
	paths := []string{filepath.Clean(path)}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		paths = append(paths, real)
	}
	for _, p := range paths {
		if g.SelfDir != "" && within(p, g.SelfDir) {
			return ErrReadOnly
		}
		if slices.Contains(g.Files, p) {
			return ErrProtected
		}
		if filepath.Base(p) == ".env" && slices.Contains(g.Projects, filepath.Dir(p)) {
			return ErrProtected
		}
	}
	return nil
}

// ---- Encoding ----

type textEncoding struct {
	name string
	bom  []byte
	enc  encoding.Encoding // nil: UTF-8
}

var (
	utf8Text = textEncoding{name: "UTF-8"}
	bomTexts = []textEncoding{
		{name: "UTF-8", bom: []byte{0xEF, 0xBB, 0xBF}},
		{name: "UTF-16", bom: []byte{0xFF, 0xFE}, enc: unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)},
		{name: "UTF-16", bom: []byte{0xFE, 0xFF}, enc: unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)},
	}
	// Tried in this order when a file is not UTF-8: old Chinese Windows files, then Western ones.
	legacyTexts = []textEncoding{
		{name: "GBK", enc: simplifiedchinese.GB18030},
		{name: "Windows-1252", enc: charmap.Windows1252},
	}
)

func (e textEncoding) decode(b []byte) (string, bool) {
	b = b[len(e.bom):]
	if e.enc == nil {
		return string(b), utf8.Valid(b)
	}
	s, err := e.enc.NewDecoder().Bytes(b)
	if err != nil {
		return "", false
	}
	// Only accepted when saving it unchanged gives the same bytes.
	back, err := e.enc.NewEncoder().Bytes(s)
	return string(s), err == nil && bytes.Equal(back, b)
}

func (e textEncoding) encode(s string) ([]byte, error) {
	b := []byte(s)
	if e.enc != nil {
		var err error
		if b, err = e.enc.NewEncoder().Bytes(b); err != nil {
			return nil, fmt.Errorf("this file is in %s, which does not have some of the characters you typed", e.name)
		}
	}
	return append(slices.Clone(e.bom), b...), nil
}

func decodeText(b []byte) (string, textEncoding, error) {
	for _, e := range bomTexts {
		if bytes.HasPrefix(b, e.bom) {
			if s, ok := e.decode(b); ok && !strings.ContainsRune(s, 0) {
				return s, e, nil
			}
			return "", e, ErrNotText
		}
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return "", utf8Text, ErrNotText
	}
	if utf8.Valid(b) {
		return string(b), utf8Text, nil
	}
	if bytes.IndexFunc(b, func(r rune) bool { return r < 0x20 && !strings.ContainsRune("\t\n\r\f\x1b", r) }) < 0 {
		for _, e := range legacyTexts {
			if s, ok := e.decode(b); ok {
				return s, e, nil
			}
		}
	}
	return "", utf8Text, ErrNotText
}

// ---- Line ends ----

// Browsers turn "\r\n" and "\r" into "\n" in a text field.
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func normalizeLines(s string) string { return lineEnds.Replace(s) }

// splitLines returns the lines and what ends each of them; the last one ends with "".
func splitLines(s string) (lines, ends []string) {
	for {
		i := strings.IndexAny(s, "\r\n")
		if i < 0 {
			return append(lines, s), append(ends, "")
		}
		end := s[i : i+1]
		if strings.HasPrefix(s[i:], "\r\n") {
			end = "\r\n"
		}
		lines, ends = append(lines, s[:i]), append(ends, end)
		s = s[i+len(end):]
	}
}

// restoreLines gives content the line ends of old: unchanged lines at the start and the end
// keep their own, the changed part gets the most common one.
func restoreLines(content, old string) string {
	if !strings.Contains(old, "\r") {
		return content
	}
	oldLines, oldEnds := splitLines(old)
	lines := strings.Split(content, "\n")
	count := map[string]int{}
	for _, e := range oldEnds[:len(oldEnds)-1] {
		count[e]++
	}
	common := "\n"
	for _, e := range []string{"\r\n", "\r"} {
		if count[e] > count[common] {
			common = e
		}
	}
	ends := make([]string, len(lines)) // between line i and i+1; the last stays empty
	for i := range ends[:len(ends)-1] {
		ends[i] = common
	}
	shared := min(len(lines), len(oldLines)) - 1
	first := 0
	for first < shared && lines[first] == oldLines[first] {
		ends[first] = oldEnds[first]
		first++
	}
	for i := 1; i <= shared-first && lines[len(lines)-i] == oldLines[len(oldLines)-i]; i++ {
		ends[len(lines)-i-1] = oldEnds[len(oldLines)-i-1]
	}
	var b strings.Builder
	b.Grow(len(content) + len(lines))
	for i, line := range lines {
		b.WriteString(line)
		b.WriteString(ends[i])
	}
	return b.String()
}
