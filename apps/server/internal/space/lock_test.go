package space

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func newLockService() *Service { return New(Config{}) }

func mustLock(t *testing.T, s *Service, op string, recursive bool, mode lockMode) func() {
	t.Helper()
	rel, _, err := s.acquireOp(context.Background(), "sp", op, "", recursive, mode)
	if err != nil {
		t.Fatalf("acquire %q: %v", op, err)
	}
	return rel
}

type lockResult struct {
	rel func()
	err error
}

func lockAsync(ctx context.Context, s *Service, op string, mode lockMode) <-chan lockResult {
	ch := make(chan lockResult, 1)
	go func() {
		rel, _, err := s.acquireOp(ctx, "sp", op, "", false, mode)
		ch <- lockResult{rel, err}
	}()
	return ch
}

// waitQueued blocks until n callers are queued on the space.
func waitQueued(t *testing.T, s *Service, n int) {
	t.Helper()
	for i := 0; i < 500; i++ {
		s.mu.Lock()
		got := len(s.states["sp"].waiters)
		s.mu.Unlock()
		if got == n {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("expected %d queued callers", n)
}

func TestMutationWaitsInFIFOOrder(t *testing.T) {
	s := newLockService()
	rel := mustLock(t, s, "first", false, lockWait)
	var order []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, op := range []string{"second", "third", "fourth"} {
		ch := lockAsync(context.Background(), s, op, lockWait)
		waitQueued(t, s, i+1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := <-ch
			if r.err != nil {
				t.Errorf("%s: %v", op, r.err)
				return
			}
			mu.Lock()
			order = append(order, op)
			mu.Unlock()
			r.rel()
		}()
	}
	rel()
	wg.Wait()
	if len(order) != 3 || order[0] != "second" || order[1] != "third" || order[2] != "fourth" {
		t.Fatalf("order: %v", order)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.states["sp"].running {
		t.Fatal("lock still held")
	}
}

func TestMutationTimesOutBehindALongMutation(t *testing.T) {
	old := mutationWait
	mutationWait = 50 * time.Millisecond
	defer func() { mutationWait = old }()
	s := newLockService()
	rel := mustLock(t, s, "slow", false, lockWait)
	start := time.Now()
	_, _, err := s.acquireOp(context.Background(), "sp", "late", "", false, lockWait)
	if !errors.Is(err, domain.ErrScanRunning) {
		t.Fatalf("err: %v", err)
	}
	if d := time.Since(start); d < 40*time.Millisecond || d > 2*time.Second {
		t.Fatalf("waited %v", d)
	}
	waitQueued(t, s, 0) // the timed-out caller left the queue
	rel()
	rel2 := mustLock(t, s, "again", false, lockWait)
	rel2()
}

func TestMutationFailsFastBehindARecursiveScan(t *testing.T) {
	s := newLockService()
	rel := mustLock(t, s, "", true, lockTry)
	defer rel()
	start := time.Now()
	_, _, err := s.acquireOp(context.Background(), "sp", "rename", "", false, lockWait)
	if !errors.Is(err, domain.ErrScanRunning) {
		t.Fatalf("err: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("not fast: %v", d)
	}
}

func TestMutationWaitsBehindAShallowScan(t *testing.T) {
	s := newLockService()
	rel := mustLock(t, s, "", false, lockTry) // a mini-scan
	ch := lockAsync(context.Background(), s, "rename", lockWait)
	waitQueued(t, s, 1)
	rel()
	r := <-ch
	if r.err != nil {
		t.Fatal(r.err)
	}
	r.rel()
}

func TestMiniScansNeverWait(t *testing.T) {
	s := newLockService()
	rel := mustLock(t, s, "move", false, lockWait)
	defer rel()
	if _, _, err := s.acquireOp(context.Background(), "sp", "", "x", false, lockTry); !errors.Is(err, domain.ErrScanRunning) {
		t.Fatalf("mini-scan behind a mutation: %v", err)
	}
	s.mu.Lock()
	n := len(s.states["sp"].waiters)
	s.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d waiters", n)
	}
}

// A scan queues behind mutations (so that a stream of them cannot starve it),
// is refused behind another scan, and makes later mutations fail fast.
func TestScanQueuesBehindMutationsButNotBehindScans(t *testing.T) {
	s := newLockService()
	rel := mustLock(t, s, "move", false, lockWait)
	ch := make(chan lockResult, 1)
	go func() {
		r, _, err := s.acquireOp(context.Background(), "sp", "", "", true, lockScan)
		ch <- lockResult{r, err}
	}()
	waitQueued(t, s, 1)
	if _, _, err := s.acquireOp(context.Background(), "sp", "", "", true, lockScan); !errors.Is(err, domain.ErrScanRunning) {
		t.Fatalf("second scan: %v", err)
	}
	if _, _, err := s.acquireOp(context.Background(), "sp", "rename", "", false, lockWait); !errors.Is(err, domain.ErrScanRunning) {
		t.Fatalf("mutation behind a queued recursive scan: %v", err)
	}
	rel()
	r := <-ch
	if r.err != nil {
		t.Fatal(r.err)
	}
	s.mu.Lock()
	scanning := s.states["sp"].op == "" && s.states["sp"].recursive
	s.mu.Unlock()
	if !scanning {
		t.Fatal("the scan does not hold the lock")
	}
	r.rel()
}
func TestPatientIngestWaitsBehindARecursiveScan(t *testing.T) {
	s := newLockService()
	rel := mustLock(t, s, "", true, lockTry)
	ch := lockAsync(context.Background(), s, "replace", lockPatient)
	waitQueued(t, s, 1)
	select {
	case r := <-ch:
		t.Fatalf("returned early: %v", r.err)
	case <-time.After(100 * time.Millisecond):
	}
	// A short-wait mutation arriving now still fails fast: the scan is the holder.
	if _, _, err := s.acquireOp(context.Background(), "sp", "rename", "", false, lockWait); !errors.Is(err, domain.ErrScanRunning) {
		t.Fatalf("mutation behind the scan: %v", err)
	}
	rel()
	r := <-ch
	if r.err != nil {
		t.Fatal(r.err)
	}
	r.rel()
}

func TestWaitHonoursContextCancellation(t *testing.T) {
	s := newLockService()
	rel := mustLock(t, s, "", true, lockTry)
	defer rel()
	ctx, cancel := context.WithCancel(context.Background())
	ch := lockAsync(ctx, s, "replace", lockPatient)
	waitQueued(t, s, 1)
	cancel()
	r := <-ch
	if !errors.Is(r.err, context.Canceled) {
		t.Fatalf("err: %v", r.err)
	}
	waitQueued(t, s, 0)
}
