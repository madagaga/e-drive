package space

import (
	"context"
	"math"
	"sync"
	"time"

	"e-drive/internal/domain"
)

const (
	// capacityTTL is how long the figures of a disk are reused.
	capacityTTL = 10 * time.Second
	// capacityWait is how long a caller waits for the disks before answering without the slow ones.
	capacityWait = 300 * time.Millisecond
)

// capacityEntry is one measure of the disk of a space. val and ok are set before done is closed.
type capacityEntry struct {
	started, finished time.Time
	done              chan struct{}
	val               domain.Capacity
	ok                bool
}

type capacityCache struct {
	mu      sync.Mutex
	entries map[string]*capacityEntry // by space id
}

func (e *capacityEntry) finishedAlready() bool {
	select {
	case <-e.done:
		return true
	default:
		return false
	}
}

// Capacities returns the size and free space of the disk of each active space, by space id. A space whose disk is
// unreachable, was replaced, or does not answer in time is left out. A disk that hangs (a dead network mount) is
// measured by one goroutine at most and delays one call only.
func (s *Service) Capacities(ctx context.Context, spaces []domain.Space) map[string]domain.Capacity {
	c := &s.capacity
	pending := map[string]*capacityEntry{}
	now := time.Now()
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[string]*capacityEntry{}
	}
	for _, sp := range spaces {
		if sp.Status != domain.SpaceActive {
			continue
		}
		e := c.entries[sp.ID]
		if e == nil || (e.finishedAlready() && now.Sub(e.finished) >= capacityTTL) {
			e = &capacityEntry{started: now, done: make(chan struct{})}
			c.entries[sp.ID] = e
			go s.measure(context.WithoutCancel(ctx), sp, e)
		}
		pending[sp.ID] = e
	}
	c.mu.Unlock()

	wait, cancel := context.WithTimeout(ctx, capacityWait)
	defer cancel()
	out := make(map[string]domain.Capacity, len(pending))
	for id, e := range pending {
		if now.Sub(e.started) < capacityWait { // an older measure has had its chance
			select {
			case <-e.done:
			case <-wait.Done():
			}
		}
		if e.finishedAlready() && e.ok {
			out[id] = e.val
		}
	}
	return out
}

func (s *Service) measure(ctx context.Context, sp domain.Space, e *capacityEntry) {
	defer func() {
		e.finished = time.Now()
		close(e.done)
	}()
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		return
	}
	if _, err := drv.Stat(ctx, ""); err != nil {
		return
	}
	// An unmounted disk leaves its mount point behind: the figures would be those of another filesystem.
	if fsid, err := drv.FSID(ctx); err != nil || (sp.FsID != "" && fsid != "" && fsid != sp.FsID) {
		return
	}
	d, err := s.cfg.Disk(sp.Root)
	if err != nil || d.Total > math.MaxInt64 {
		return
	}
	e.val, e.ok = domain.Capacity{TotalBytes: int64(d.Total), FreeBytes: int64(min(d.Free, d.Total))}, true
}
