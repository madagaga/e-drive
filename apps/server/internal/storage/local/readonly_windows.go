//go:build windows

package local

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// readOnlyFS reports whether the volume holding dir is read-only
// (FILE_READ_ONLY_VOLUME), without writing anything.
func readOnlyFS(dir string) (bool, error) {
	vol := filepath.VolumeName(dir)
	if vol == "" {
		return false, nil
	}
	p, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false, err
	}
	var flags uint32
	if err := windows.GetVolumeInformation(p, nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return false, err
	}
	return flags&windows.FILE_READ_ONLY_VOLUME != 0, nil
}
