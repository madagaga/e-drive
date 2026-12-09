package media

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Status is a snapshot of the background work, for the status page.
type Status struct {
	// Queued is the number of derivatives waiting in the in-memory queue, Running the number being generated.
	Queued, Running int
	// Failed is the number of derivatives that failed since the server started; LastError is the latest reason.
	Failed    int
	LastError string
}

// Status returns the state of the thumbnail queue.
func (s *Service) Status() Status {
	s.q.mu.Lock()
	queued, running := len(s.q.queued), len(s.q.running)
	s.q.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Queued: queued, Running: running, Failed: len(s.failed), LastError: s.lastErr}
}

// ClearCache deletes every cached thumbnail and returns the number of files and bytes removed. It is safe at
// any time: a missing derivative is generated again when it is asked for.
func (s *Service) ClearCache() (files int, bytes int64, err error) {
	dir := s.cache.dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, 0, nil
		}
		return 0, 0, err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, werr error) error {
			if werr == nil && !d.IsDir() {
				if fi, ierr := d.Info(); ierr == nil {
					files++
					bytes += fi.Size()
				}
			}
			return nil
		})
		if rerr := os.RemoveAll(p); rerr != nil && err == nil {
			err = rerr
		}
	}
	s.mu.Lock()
	s.failed, s.lastErr = map[string]string{}, ""
	s.mu.Unlock()
	return files, bytes, err
}
