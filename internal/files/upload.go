package files

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// An upload is written to a hidden part file next to its destination and renamed into
// place once complete, so a broken upload never leaves a half file under the real name.
// The ID only depends on the file and its destination: choosing the same file again,
// even after a page reload or a server restart, continues where it stopped.
const (
	partPrefix = ".yrm-upload-"
	// BackupPrefix starts the name of an unfinished backup; Files does not show those.
	BackupPrefix = partPrefix + "backup-"
	// RestorePrefix starts the name of the folder a backup is unpacked in.
	RestorePrefix = partPrefix + "restore-"
	partMaxAge = 7 * 24 * time.Hour
)

var (
	// ErrOffset means the chunk does not continue the part file; ask for the offset again.
	ErrOffset = errors.New("upload out of step")
	// ErrBusy means another request is still writing to this upload.
	ErrBusy = errors.New("upload busy")

	reUploadID = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// Upload describes one file being uploaded.
type Upload struct {
	Dir      string `json:"dir"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"` // milliseconds, kept on the finished file
	Conflict string `json:"conflict"` // "" (refuse) | "replace" | "keep"
}

func (u Upload) id() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%d\x00%d", filepath.Clean(u.Dir), u.Name, u.Size, u.Modified))
	return hex.EncodeToString(sum[:16])
}

func (m *Manager) lockUpload(id string) bool {
	m.uploadMu.Lock()
	defer m.uploadMu.Unlock()
	if m.uploads[id] {
		return false
	}
	if m.uploads == nil {
		m.uploads = map[string]bool{}
	}
	m.uploads[id] = true
	return true
}

func (m *Manager) unlockUpload(id string) {
	m.uploadMu.Lock()
	defer m.uploadMu.Unlock()
	delete(m.uploads, id)
}

// openUpload checks the request and opens the root; part is the part file inside it.
func (m *Manager) openUpload(dir, id string, g Guard) (root *os.Root, rel, part string, err error) {
	if !reUploadID.MatchString(id) {
		return nil, "", "", errors.New("invalid upload id")
	}
	if err := checkWritable(dir, g); err != nil {
		return nil, "", "", err
	}
	root, rel, err = m.open(dir)
	if err != nil {
		return nil, "", "", err
	}
	return root, rel, filepath.Join(rel, partPrefix+id), nil
}

// StartUpload prepares (or finds) the part file and returns how much of it already exists.
// free is the space available in the folder, or negative when unknown.
func (m *Manager) StartUpload(u Upload, free int64, g Guard) (id string, offset int64, err error) {
	if err := ValidateName(u.Name); err != nil {
		return "", 0, err
	}
	if u.Size < 0 {
		return "", 0, errors.New("invalid size")
	}
	id = u.id()
	root, rel, part, err := m.openUpload(u.Dir, id, g)
	if err != nil {
		return "", 0, err
	}
	defer root.Close()
	if _, err := m.target(root, rel, u); err != nil {
		return "", 0, err
	}
	m.removeStaleParts(root, rel)
	f, err := root.OpenFile(part, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	offset = info.Size()
	if offset > u.Size { // cannot be ours
		if err := f.Truncate(0); err != nil {
			return "", 0, err
		}
		offset = 0
	}
	if free >= 0 && u.Size-offset > free {
		if offset == 0 {
			_ = root.Remove(part)
		}
		return "", 0, ErrNoSpace
	}
	return id, offset, nil
}

// WriteChunk appends body to the part file. What was received before a broken connection
// is kept; the returned offset is where the next chunk starts.
func (m *Manager) WriteChunk(dir, id string, offset int64, body io.Reader, g Guard) (int64, error) {
	if !m.lockUpload(id) {
		return 0, ErrBusy
	}
	defer m.unlockUpload(id)
	root, _, part, err := m.openUpload(dir, id, g)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	f, err := root.OpenFile(part, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, ErrOffset
		}
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return 0, err
	}
	if info.Size() != offset {
		f.Close()
		return info.Size(), ErrOffset
	}
	n, err := io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return offset + n, err
}

// FinishUpload moves the complete part file into place and returns the final name.
func (m *Manager) FinishUpload(u Upload, g Guard) (string, error) {
	if err := ValidateName(u.Name); err != nil {
		return "", err
	}
	id := u.id()
	if !m.lockUpload(id) {
		return "", ErrBusy
	}
	defer m.unlockUpload(id)
	root, rel, part, err := m.openUpload(u.Dir, id, g)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Stat(part)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", ErrOffset
		}
		return "", err
	}
	if info.Size() != u.Size {
		return "", ErrOffset
	}
	name, err := m.target(root, rel, u)
	if err != nil {
		return "", err
	}
	target := filepath.Join(rel, name)
	if old, err := root.Lstat(target); err == nil {
		applyOwner(root, part, old, old.Mode().Perm())
	} else {
		inherit(root, rel, part, false)
	}
	if u.Modified > 0 {
		t := time.UnixMilli(u.Modified)
		_ = root.Chtimes(part, t, t)
	}
	return name, root.Rename(part, target)
}

// CancelUpload deletes the part file.
func (m *Manager) CancelUpload(dir, id string, g Guard) error {
	root, _, part, err := m.openUpload(dir, id, g)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(part); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// target picks the final name according to u.Conflict.
func (m *Manager) target(root *os.Root, rel string, u Upload) (string, error) {
	name, _, err := pickName(root, rel, u.Name, u.Conflict, false)
	return name, err
}

// pickName decides how a new item is called in the folder rel. old is the file it
// replaces, if any.
func pickName(root *os.Root, rel, name, conflict string, dir bool) (final string, old os.FileInfo, err error) {
	old, err = root.Lstat(filepath.Join(rel, name))
	if errors.Is(err, fs.ErrNotExist) {
		return name, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	switch conflict {
	case "replace":
		if dir || !old.Mode().IsRegular() {
			return "", nil, errors.New("only a file can be replaced")
		}
		return name, old, nil
	case "keep":
		ext := ""
		if !dir {
			ext = filepath.Ext(name)
			if strings.HasSuffix(strings.TrimSuffix(name, ext), ".tar") {
				ext = ".tar" + ext
			}
		}
		base := strings.TrimSuffix(name, ext)
		if base == "" { // ".env"
			base, ext = ext, ""
		}
		for i := 1; i < 10000; i++ {
			name := fmt.Sprintf("%s (%d)%s", base, i, ext)
			if _, err := root.Lstat(filepath.Join(rel, name)); errors.Is(err, fs.ErrNotExist) {
				return name, nil, nil
			}
		}
	}
	return "", nil, ErrExists
}

// removeStaleParts drops uploads in this folder that nobody continued for a week.
func (m *Manager) removeStaleParts(root *os.Root, rel string) {
	f, err := root.Open(rel)
	if err != nil {
		return
	}
	defer f.Close()
	items, _ := f.ReadDir(-1)
	for _, it := range items {
		if !strings.HasPrefix(it.Name(), partPrefix) || strings.HasPrefix(it.Name(), jobPrefix) {
			continue
		}
		if info, err := it.Info(); err == nil && time.Since(info.ModTime()) > partMaxAge {
			_ = root.Remove(filepath.Join(rel, it.Name()))
		}
	}
}
