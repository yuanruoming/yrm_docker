//go:build !linux

package backup

import (
	"archive/tar"
	"os"
)

type fileID struct{ dev, ino uint64 }

func idOf(os.FileInfo) (fileID, bool) { return fileID{}, false }
func xattrs(string) map[string]string { return nil }
func DiskID(string) string            { return "" }
func SameDisk(string, string) bool    { return false }
func GiveTo(string, os.FileInfo)      {}

func ignoreDenied(err error) error                     { return err }
func lchown(*os.Root, string, int, int) error          { return nil }
func setMeta(*os.File, os.FileMode, *tar.Header) error { return nil }
func copyMeta(string, os.FileInfo, string) error       { return nil }
