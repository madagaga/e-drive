package sysinfo

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Limits of the walk of the state directory: a huge cache must not keep the server busy.
const (
	walkMaxEntries = 500_000
	walkMaxTime    = 5 * time.Second
	// StateCacheTTL is how long a measurement is reused.
	StateCacheTTL = time.Minute
)

// StateUsage is the size of what e-drive itself stores in its state directory, in bytes.
type StateUsage struct {
	Databases  int64 // the system database and the space indexes
	Thumbnails int64 // <state>/cache/thumbs
	Trash      int64 // <state>/spaces-data/<space>/trash
	Versions   int64 // <state>/spaces-data/<space>/versions
	Other      int64 // temporary files and the rest
	Total      int64
	// Truncated is true when the walk hit its time or size cap: the figures are then lower bounds.
	Truncated bool
	At        time.Time
}

// MeasureState walks stateDir and sums what it finds by category. It stops early (Truncated) after
// walkMaxEntries entries or walkMaxTime.
func MeasureState(ctx context.Context, stateDir string) StateUsage {
	var u StateUsage
	deadline := time.Now().Add(walkMaxTime)
	entries := 0
	_ = filepath.WalkDir(stateDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if entries++; entries > walkMaxEntries || entries%256 == 0 && (time.Now().After(deadline) || ctx.Err() != nil) {
			u.Truncated = true
			return fs.SkipAll
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		size := fi.Size()
		rel, err := filepath.Rel(stateDir, p)
		if err != nil {
			return nil
		}
		switch classify(filepath.ToSlash(rel)) {
		case "databases":
			u.Databases += size
		case "thumbnails":
			u.Thumbnails += size
		case "trash":
			u.Trash += size
		case "versions":
			u.Versions += size
		default:
			u.Other += size
		}
		u.Total += size
		return nil
	})
	u.At = time.Now()
	return u
}

// classify names the category of a file by its path relative to the state directory (slash-separated).
func classify(rel string) string {
	parts := strings.Split(rel, "/")
	switch {
	case len(parts) == 1 && strings.HasPrefix(parts[0], "system.db"):
		return "databases"
	case parts[0] == "spaces":
		return "databases"
	case len(parts) >= 2 && parts[0] == "cache" && parts[1] == "thumbs":
		return "thumbnails"
	case len(parts) >= 4 && parts[0] == "spaces-data" && parts[2] == "trash":
		return "trash"
	case len(parts) >= 4 && parts[0] == "spaces-data" && parts[2] == "versions":
		return "versions"
	}
	return "other"
}

// StateMeter measures the state directory at most once per StateCacheTTL.
type StateMeter struct {
	dir string
	now func() time.Time

	mu   sync.Mutex
	last StateUsage
	done bool
}

// NewStateMeter returns a meter for stateDir (now defaults to time.Now).
func NewStateMeter(stateDir string, now func() time.Time) *StateMeter {
	if now == nil {
		now = time.Now
	}
	return &StateMeter{dir: stateDir, now: now}
}

// Usage returns the last measurement when it is recent enough, else measures again.
func (m *StateMeter) Usage(ctx context.Context) StateUsage {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.done && m.now().Sub(m.last.At) < StateCacheTTL {
		return m.last
	}
	m.last = MeasureState(ctx, m.dir)
	m.last.At = m.now()
	m.done = true
	return m.last
}

// Invalidate forgets the last measurement (after the cache was cleared, say).
func (m *StateMeter) Invalidate() {
	m.mu.Lock()
	m.done = false
	m.mu.Unlock()
}
