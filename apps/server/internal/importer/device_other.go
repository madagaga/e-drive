//go:build !unix

package importer

// deviceOf cannot tell the devices apart here: no folder is reported as a mount. It is a variable so that tests can
// pretend a folder is a mount.
var deviceOf = func(string) (uint64, bool) { return 0, false }
