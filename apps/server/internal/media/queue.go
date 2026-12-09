package media

import (
	"container/heap"
	"sync"
)

// Priority orders the work: what a client is waiting for comes first, then the
// files that just arrived, then the backfill of an existing library.
type Priority int

// Priorities, lowest first.
const (
	PrioBackfill Priority = iota
	PrioRecent
	PrioOnDemand
)

// ref identifies one unit of work: the media row of a file of a space (Tag empty), or one derivative of
// a processed file (Tag is a Variant tag: "l", "g90"...).
type ref struct{ SpaceID, NodeUUID, Tag string }

type item struct {
	ref
	kind  string
	prio  Priority
	seq   uint64
	index int // position in its heap
}

// itemHeap is a max-heap on priority, first in first out within a priority.
type itemHeap []*item

func (h itemHeap) Len() int { return len(h) }
func (h itemHeap) Less(i, j int) bool {
	if h[i].prio != h[j].prio {
		return h[i].prio > h[j].prio
	}
	return h[i].seq < h[j].seq
}
func (h itemHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index, h[j].index = i, j
}
func (h *itemHeap) Push(x any) {
	it := x.(*item)
	it.index = len(*h)
	*h = append(*h, it)
}
func (h *itemHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	old[n-1] = nil
	*h = old[:n-1]
	return it
}

// queue holds the pending work in memory (it is rebuilt from the media table
// after a restart), one heap per kind so that images and videos have their own
// workers, with each reference queued or running at most once.
type queue struct {
	mu       sync.Mutex
	cond     *sync.Cond
	heaps    map[string]*itemHeap
	queued   map[ref]*item
	running  map[ref]struct{}
	seq      uint64
	closed   bool
	onIdle   func() // called (without the lock) when the last queued item was taken
	capacity int    // bound on queued items; extra backfill is refused
}

func newQueue(capacity int, onIdle func()) *queue {
	q := &queue{heaps: map[string]*itemHeap{}, queued: map[ref]*item{}, running: map[ref]struct{}{}, onIdle: onIdle, capacity: capacity}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// push queues a reference, or raises the priority of one already queued. It
// returns false when the reference is running, or when the queue is full and the
// priority is that of the backfill (recent and on-demand work is always accepted).
func (q *queue) push(r ref, kind string, prio Priority) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return false
	}
	if _, busy := q.running[r]; busy {
		return false
	}
	if it, ok := q.queued[r]; ok {
		if prio > it.prio {
			it.prio = prio
			heap.Fix(q.heaps[it.kind], it.index)
		}
		return true
	}
	if prio == PrioBackfill && len(q.queued) >= q.capacity {
		return false
	}
	h := q.heaps[kind]
	if h == nil {
		h = &itemHeap{}
		q.heaps[kind] = h
	}
	q.seq++
	it := &item{ref: r, kind: kind, prio: prio, seq: q.seq}
	heap.Push(h, it)
	q.queued[r] = it
	q.cond.Broadcast()
	return true
}

// pop blocks until an item of that kind is available (it then counts as running
// until done is called), or the queue is closed (ok is false).
func (q *queue) pop(kind string) (it *item, ok bool) {
	q.mu.Lock()
	for {
		if q.closed {
			q.mu.Unlock()
			return nil, false
		}
		if h := q.heaps[kind]; h != nil && h.Len() > 0 {
			break
		}
		q.cond.Wait()
	}
	it = heap.Pop(q.heaps[kind]).(*item)
	delete(q.queued, it.ref)
	q.running[it.ref] = struct{}{}
	q.mu.Unlock()
	return it, true
}

// done marks a running item as finished.
func (q *queue) done(r ref) {
	q.mu.Lock()
	delete(q.running, r)
	idle := len(q.queued) == 0 && !q.closed
	q.mu.Unlock()
	if idle && q.onIdle != nil {
		q.onIdle()
	}
}

// size returns the number of queued items.
func (q *queue) size() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.queued)
}

// idle reports whether nothing is queued or running.
func (q *queue) idle() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.queued) == 0 && len(q.running) == 0
}

// has reports whether the reference is queued or running.
func (q *queue) has(r ref) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, a := q.queued[r]
	_, b := q.running[r]
	return a || b
}

func (q *queue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}
