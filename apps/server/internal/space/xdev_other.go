//go:build !windows

package space

import "syscall"

// ErrCrossDevice is what a rename returns when source and target are on
// different filesystems: EXDEV.
var ErrCrossDevice error = syscall.EXDEV
