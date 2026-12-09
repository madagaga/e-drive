//go:build !linux && !windows

package local

// readOnlyFS cannot tell on this OS: report writable, writes then fail with
// domain.ErrReadOnly if the filesystem refuses them.
func readOnlyFS(string) (bool, error) { return false, nil }
