//go:build !unix && !windows

package local

import "io/fs"

func fileID(string, fs.FileInfo) string { return "" }

func cheapFileID(fs.FileInfo) string { return "" }

func fsID(string) (string, error) { return "", nil }
