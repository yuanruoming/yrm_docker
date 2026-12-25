//go:build !linux

package backup

import "os"

type fileID struct{ dev, ino uint64 }

func idOf(os.FileInfo) (fileID, bool) { return fileID{}, false }
func xattrs(string) map[string]string { return nil }
func DiskID(string) string            { return "" }
func SameDisk(string, string) bool    { return false }
func GiveTo(string, os.FileInfo)      {}
