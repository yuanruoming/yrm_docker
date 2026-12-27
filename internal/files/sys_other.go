//go:build !linux

package files

import "os"

func ownerOf(os.FileInfo) (uid, gid int, ok bool) { return 0, 0, false }

func mountPoints() []string { return nil }

func syncDisk(*os.File) error { return nil }
