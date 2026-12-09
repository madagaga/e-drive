//go:build unix

package local

import (
	"fmt"
	"io/fs"
	"syscall"
)

// fileID returns "dev:inode" from the stat data already carried by fi.
func fileID(_ string, fi fs.FileInfo) string {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%x:%x", uint64(st.Dev), uint64(st.Ino)) //nolint:unconvert // Dev is int32 on some unixes
}

// cheapFileID is the identity carried by a directory listing entry: free on Unix.
func cheapFileID(fi fs.FileInfo) string { return fileID("", fi) }

// fsID returns the device id of the directory at full.
func fsID(full string) (string, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(full, &st); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", uint64(st.Dev)), nil //nolint:unconvert
}
