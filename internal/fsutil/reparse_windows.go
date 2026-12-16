//go:build windows

package fsutil

import (
	"os"
	"syscall"
)

// IsFileInfoReparseOrSymlink reports whether fi represents a symlink, Windows
// reparse point (including NTFS directory junctions), or irregular file.
func IsFileInfoReparseOrSymlink(fi os.FileInfo) bool {
	if fi == nil {
		return false
	}
	if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return true
	}
	if attr, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && attr != nil {
		return attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}

// IsReparseOrSymlink checks path via Lstat and returns true if it is a symlink
// or Windows reparse point (such as an NTFS junction).
func IsReparseOrSymlink(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return IsFileInfoReparseOrSymlink(info), nil
}
