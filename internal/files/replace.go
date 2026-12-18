package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// ReplaceFile writes data next to path and renames it into place: when the disk is full
// or the power fails, the old file is still whole. An existing file keeps its owner and
// permissions, a new one gets mode. A link stays a link, its target is replaced.
func ReplaceFile(path string, data []byte, mode fs.FileMode) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	old, err := os.Stat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), partPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // nothing left to remove after the rename
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if old != nil {
		mode = old.Mode().Perm()
		if uid, gid, ok := ownerOf(old); ok {
			_ = os.Lchown(f.Name(), uid, gid)
		}
	}
	// Best effort: FAT / NTFS disks have no permissions to set.
	_ = os.Chmod(f.Name(), mode)
	return os.Rename(f.Name(), path)
}
