package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"e-drive/internal/contenthash"
	"e-drive/internal/dedup"
	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

// unreadable makes one file of a driver impossible to open.
type unreadable struct {
	storage.Driver
	path string
}

func (u unreadable) OpenRange(ctx context.Context, p string, off, length int64) (io.ReadCloser, error) {
	if p == u.path {
		return nil, errors.New("permission denied")
	}
	return u.Driver.OpenRange(ctx, p, off, length)
}

// A first pass can take days: the groups must be recomputed while it goes on, not only at its end.
func TestHashingAnnouncesItsProgress(t *testing.T) {
	d := newDedupEnv(t)
	files := map[string]string{}
	for i := range 5 {
		files[fmt.Sprintf("f%d.bin", i)] = blob(int64(i+1), 3000)
	}
	d.space("docs", files)
	calls := func(every time.Duration) int {
		n := 0
		contenthash.New(contenthash.Config{
			Spaces: d.core.Store, Nodes: d.core.nodes, Drivers: d.drivers, Pause: noPause,
			Done: func(string) { n++ }, DoneEvery: every,
		}).HashAll(d.ctx)
		return n
	}
	if n := calls(time.Nanosecond); n < 2 {
		t.Fatalf("a long pass announced its progress %d times", n)
	}
	if n := calls(time.Nanosecond); n != 0 {
		t.Fatalf("a pass without anything to hash announced %d times", n)
	}
}

// What was hashed before a scan cuts the pass short counts too.
func TestInterruptedHashingAnnouncesWhatItDid(t *testing.T) {
	d := newDedupEnv(t)
	d.space("docs", map[string]string{"a.bin": blob(1, 3000), "b.bin": blob(2, 3000)})
	done, looks := 0, 0
	contenthash.New(contenthash.Config{
		Spaces: d.core.Store, Nodes: d.core.nodes, Drivers: d.drivers, Pause: noPause,
		Done:     func(string) { done++ },
		Scanning: func(context.Context, string) bool { looks++; return looks > 1 },
	}).HashAll(d.ctx)
	if done != 1 {
		t.Fatalf("announced %d times, want 1", done)
	}
}

// Nobody waits for a file that cannot be read: the analysis would never end.
func TestPendingLeavesOutUnreadableFiles(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("docs", map[string]string{"ok.bin": blob(1, 3000), "locked.bin": blob(2, 3000)})
	h := contenthash.New(contenthash.Config{
		Spaces: d.core.Store, Nodes: d.core.nodes, Pause: noPause,
		Drivers: func(s domain.Space) (storage.Driver, error) {
			drv, err := d.drivers(s)
			return unreadable{Driver: drv, path: "locked.bin"}, err
		},
	})
	if n := h.Pending(); n != 2 {
		t.Fatalf("pending before the pass = %d, want 2", n)
	}
	h.HashAll(d.ctx)
	if n := h.Pending(); n != 0 {
		t.Fatalf("pending after the pass = %d, want 0", n)
	}
	if n := d.unhashed(sp); n != 1 {
		t.Fatalf("files without a hash = %d, want 1 (tried again later)", n)
	}
}

// While files are being hashed the groups change every few minutes: one notification per period, not one per round.
func TestDuplicatesAreNotAnnouncedAtEveryRoundWhileHashing(t *testing.T) {
	d := newDedupEnv(t)
	d.space("docs", map[string]string{"a1.bin": blob(1, 3000), "a2.bin": blob(1, 3000), "b1.bin": blob(2, 3000), "b2.bin": blob(2, 3000)})
	pending, now := 0, time.Now()
	var counts []any
	svc := dedup.New(dedup.Config{
		Spaces: d.core.Store, Nodes: d.core.nodes, Drivers: d.drivers,
		Pending: func() int { return pending }, Now: func() time.Time { return now },
		Notify: func(_ context.Context, n domain.Notification) { counts = append(counts, n.Params["count"]) },
	})
	round := func() {
		t.Helper()
		if err := svc.Refresh(d.ctx); err != nil {
			t.Fatal(err)
		}
	}
	round() // the baseline: nothing hashed yet
	pending = 4
	d.hasher(noPause).HashAll(d.ctx)
	now = now.Add(10 * time.Minute)
	round()
	if len(counts) != 0 {
		t.Fatalf("announced during the hashing: %v", counts)
	}
	now = now.Add(time.Hour)
	round()
	round()
	if len(counts) != 1 || counts[0] != 2 {
		t.Fatalf("after an hour: %v, want one notification for 2 groups", counts)
	}
}
