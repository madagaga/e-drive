//go:build unix

package fsutil

import (
	"os"
	"syscall"
)

// sameDevice reports whether two open files are on the same filesystem, where the kernel can copy between them.
func sameDevice(a, b *os.File) bool {
	ai, err := a.Stat()
	if err != nil {
		return false
	}
	bi, err := b.Stat()
	if err != nil {
		return false
	}
	as, ok1 := ai.Sys().(*syscall.Stat_t)
	bs, ok2 := bi.Sys().(*syscall.Stat_t)
	return ok1 && ok2 && as.Dev == bs.Dev
}
