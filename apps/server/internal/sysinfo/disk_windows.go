//go:build windows

package sysinfo

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func diskUsage(path string) (Disk, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return Disk{}, fmt.Errorf("disk usage %s: %w", path, err)
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &free); err != nil {
		return Disk{}, fmt.Errorf("GetDiskFreeSpaceEx %s: %w", path, err)
	}
	return Disk{Total: total, Used: total - min(free, total), Free: avail}, nil
}
