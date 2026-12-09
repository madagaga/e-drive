//go:build !windows

package sysinfo

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func diskUsage(path string) (Disk, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Disk{}, fmt.Errorf("statfs %s: %w", path, err)
	}
	bs := uint64(st.Bsize)
	total := uint64(st.Blocks) * bs
	free := uint64(st.Bavail) * bs
	return Disk{Total: total, Used: total - min(uint64(st.Bfree)*bs, total), Free: free}, nil
}
