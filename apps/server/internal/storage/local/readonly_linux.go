//go:build linux

package local

import "syscall"

// stRdonly is ST_RDONLY: the filesystem is mounted read-only.
const stRdonly = 1

// readOnlyFS reports whether the filesystem holding dir is mounted read-only.
// It only reads the mount flags (statfs), nothing is written.
func readOnlyFS(dir string) (bool, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return false, err
	}
	return st.Flags&stRdonly != 0, nil
}
