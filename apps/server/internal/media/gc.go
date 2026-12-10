package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"e-drive/internal/domain"
)

const (
	// gcGrace is how old a derivative must be before the collector may delete it: a thumbnail is written a moment
	// before the media row that names it, so a young file may simply not be referenced yet.
	gcGrace = time.Hour
	// gcBatch is how many derivatives are checked against the databases at once; it bounds the memory used.
	gcBatch = 500
	// gcPause is the pause between two batches: the collector yields to the thumbnail workers and to requests.
	gcPause = 20 * time.Millisecond
)

// GCReport is what a collection removed.
type GCReport struct {
	// Scanned is the number of derivative files looked at, Files and Bytes what was deleted.
	Scanned int
	Files   int
	Bytes   int64
}

type gcFile struct {
	path string
	size int64
}

// CollectGarbage deletes the cached derivatives whose content key no media row of any space refers to any more
// (the file was deleted, moved out of reach, purged from the trash, or edited: its key changed). Derivatives are
// keyed by content, so a file that merely moved or was renamed keeps its thumbnail.
//
// It refuses to run when a space is not active: the media rows of an offline or suspended space cannot be read, so
// its thumbnails would look orphaned. It walks the cache a batch at a time and never holds more than gcBatch file
// names. Files younger than an hour are left alone. It is safe to run at any time and from several callers (the
// second one is refused while the first runs).
func (s *Service) CollectGarbage(ctx context.Context) (GCReport, error) {
	var rep GCReport
	if !s.gcMu.TryLock() {
		return rep, fmt.Errorf("the thumbnail cache is already being cleaned up: %w", domain.ErrConflict)
	}
	defer s.gcMu.Unlock()

	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return rep, fmt.Errorf("list spaces: %w", err)
	}
	stores := make([]domain.NodeStore, 0, len(spaces))
	for _, sp := range spaces {
		if sp.Status != domain.SpaceActive {
			return rep, fmt.Errorf("space %q is %s, its thumbnails cannot be told from unused ones: %w", sp.Name, sp.Status, domain.ErrConflict)
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			return rep, fmt.Errorf("open space %q: %w", sp.Name, err)
		}
		stores = append(stores, ns)
	}

	shards, err := os.ReadDir(s.cache.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return rep, nil
		}
		return rep, fmt.Errorf("read thumbnail cache: %w", err)
	}
	cutoff := s.cfg.Now().Add(-gcGrace)
	batch := map[string][]gcFile{}
	n := 0
	flush := func() error {
		defer func() { batch, n = map[string][]gcFile{}, 0 }()
		if len(batch) == 0 {
			return nil
		}
		keys := make([]string, 0, len(batch))
		for k := range batch {
			keys = append(keys, k)
		}
		for _, ns := range stores {
			used, err := ns.UsedContentKeys(ctx, keys)
			if err != nil {
				return fmt.Errorf("check content keys: %w", err)
			}
			for _, k := range used {
				delete(batch, k)
			}
		}
		for _, files := range batch {
			for _, f := range files {
				if err := os.Remove(f.path); err != nil && !errors.Is(err, os.ErrNotExist) {
					s.cfg.Log.Warn("thumbnail cleanup: remove failed", "path", f.path, "err", err)
					continue
				}
				rep.Files++
				rep.Bytes += f.size
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(gcPause):
		}
		return nil
	}

	for _, sh := range shards {
		if !sh.IsDir() {
			continue
		}
		dir := filepath.Join(s.cache.dir, sh.Name())
		d, err := os.Open(dir)
		if err != nil {
			continue
		}
		for {
			entries, rerr := d.ReadDir(gcBatch)
			for _, e := range entries {
				key, ok := derivativeKey(e.Name())
				if !ok || e.IsDir() {
					continue
				}
				fi, err := e.Info()
				if err != nil || !fi.Mode().IsRegular() || fi.ModTime().After(cutoff) {
					continue
				}
				rep.Scanned++
				batch[key] = append(batch[key], gcFile{path: filepath.Join(dir, e.Name()), size: fi.Size()})
				if n++; n >= gcBatch {
					if err := flush(); err != nil {
						d.Close()
						return rep, err
					}
				}
			}
			if rerr != nil { // io.EOF at the end of the directory
				break
			}
		}
		d.Close()
		if err := flush(); err != nil {
			return rep, err
		}
		_ = os.Remove(dir) // only succeeds when it is empty now
	}
	return rep, nil
}

// derivativeKey returns the content key of a cache file name ("<key>-g.webp", "<key>-l90.webp"...). Temporary
// files and anything else are not derivatives.
func derivativeKey(name string) (string, bool) {
	if !strings.HasSuffix(name, ".webp") || strings.Contains(name, ".tmp.") {
		return "", false
	}
	key, _, ok := strings.Cut(strings.TrimSuffix(name, ".webp"), "-")
	if !ok || !validKey(key) {
		return "", false
	}
	return key, true
}
