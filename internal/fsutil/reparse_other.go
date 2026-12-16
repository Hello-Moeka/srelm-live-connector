//go:build !windows

package fsutil

import "os"

// IsFileInfoReparseOrSymlink reports whether fi represents a symlink or
// irregular file.
func IsFileInfoReparseOrSymlink(fi os.FileInfo) bool {
	if fi == nil {
		return false
	}
	return fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0
}

// IsReparseOrSymlink checks path via Lstat and returns true if it is a symlink
// or irregular file.
func IsReparseOrSymlink(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return IsFileInfoReparseOrSymlink(info), nil
}
