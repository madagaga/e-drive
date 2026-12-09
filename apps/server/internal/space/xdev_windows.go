//go:build windows

package space

import "syscall"

// ErrCrossDevice is what a rename returns when source and target are on
// different volumes: ERROR_NOT_SAME_DEVICE (17) on Windows.
var ErrCrossDevice error = syscall.Errno(17)
