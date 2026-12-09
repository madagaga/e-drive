// Package sysinfo gathers facts about the machine and the installation for the settings page: disk usage of
// the filesystems, the size of the state directory, the external tools. It only reads, and caps its work.
package sysinfo

// Disk is the usage of the filesystem that holds a path, in bytes.
type Disk struct {
	Total uint64 // size of the filesystem
	Used  uint64 // Total minus everything free, root-reserved blocks included
	Free  uint64 // available to this process
}

// UsedPercent returns the share of the filesystem that is not available, 0-100 (0 when the size is unknown).
func (d Disk) UsedPercent() float64 {
	if d.Total == 0 {
		return 0
	}
	avail := d.Total - min(d.Free, d.Total)
	return float64(avail) * 100 / float64(d.Total)
}

// DiskUsage returns the usage of the filesystem that holds path (a directory that exists).
func DiskUsage(path string) (Disk, error) { return diskUsage(path) }
