package backup

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
)

type fileID struct{ dev, ino uint64 }

// idOf identifies a file; several: it has more than one name (hard links).
func idOf(info os.FileInfo) (id fileID, several bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileID{}, false
	}
	return fileID{uint64(st.Dev), st.Ino}, st.Nlink > 1
}

// xattrs reads extended attributes, which also hold ACLs and file capabilities, in the
// form tar stores them. Best effort: many disks have none.
func xattrs(path string) map[string]string {
	size, err := syscall.Listxattr(path, nil)
	if err != nil || size <= 0 {
		return nil
	}
	list := make([]byte, size)
	if size, err = syscall.Listxattr(path, list); err != nil {
		return nil
	}
	var out map[string]string
	for _, name := range bytes.Split(list[:size], []byte{0}) {
		if len(name) == 0 {
			continue
		}
		n, err := syscall.Getxattr(path, string(name), nil)
		if err != nil || n <= 0 {
			continue
		}
		value := make([]byte, n)
		if n, err = syscall.Getxattr(path, string(name), value); err != nil {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out["SCHILY.xattr."+string(name)] = string(value[:n])
	}
	return out
}

// DiskID names the filesystem holding path. It stays the same across restarts and tells
// a mounted disk from the empty folder that is there without it.
func DiskID(path string) string {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return ""
	}
	return strconv.FormatInt(int64(st.Fsid.X__val[0]), 16) + "." + strconv.FormatInt(int64(st.Fsid.X__val[1]), 16)
}

// SameDisk reports whether both paths are on one filesystem.
func SameDisk(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	if err1 != nil || err2 != nil {
		return false
	}
	i, _ := idOf(x)
	j, _ := idOf(y)
	return i.dev == j.dev
}

// GiveTo makes path belong to whoever owns like. Best effort: FAT has no owners.
func GiveTo(path string, like os.FileInfo) {
	if st, ok := like.Sys().(*syscall.Stat_t); ok {
		_ = os.Lchown(path, int(st.Uid), int(st.Gid))
	}
}
