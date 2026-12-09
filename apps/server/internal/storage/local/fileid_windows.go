//go:build windows

package local

import (
	"fmt"
	"io/fs"

	"golang.org/x/sys/windows"
)

func handleInfo(full string) (windows.ByHandleFileInformation, error) {
	var info windows.ByHandleFileInformation
	p, err := windows.UTF16PtrFromString(full)
	if err != nil {
		return info, err
	}
	// FILE_FLAG_BACKUP_SEMANTICS is required to open directories.
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return info, err
	}
	defer windows.CloseHandle(h)
	err = windows.GetFileInformationByHandle(h, &info)
	return info, err
}

// fileID returns "volume-serial:file-index" (GetFileInformationByHandle), or ""
// when the entry cannot be opened.
func fileID(full string, _ fs.FileInfo) string {
	info, err := handleInfo(full)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x:%x%08x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)
}

// cheapFileID: Windows listings do not carry the file index; opening each file
// to read it is left to Driver.FileID, which scans call only when needed.
func cheapFileID(fs.FileInfo) string { return "" }

// fsID returns the volume serial number of the directory at full.
func fsID(full string) (string, error) {
	info, err := handleInfo(full)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", info.VolumeSerialNumber), nil
}
