//go:build unix

package importer

import (
	"os"
	"syscall"
)

// deviceOf returns the id of the device that holds path (it tells a mounted drive from a folder of the same disk).
// It is a variable so that tests can pretend a folder is a mount.
var deviceOf = func(path string) (uint64, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return 0, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Dev), true //nolint:unconvert // Dev is int32 on some unixes
}
