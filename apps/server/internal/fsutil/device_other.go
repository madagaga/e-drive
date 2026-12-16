//go:build !unix

package fsutil

import "os"

// sameDevice is unknown here: the pooled buffer is used (there is no kernel copy to gain).
func sameDevice(_, _ *os.File) bool { return false }
