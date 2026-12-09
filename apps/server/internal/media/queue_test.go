package media

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQueuePriorityOrder(t *testing.T) {
	q := newQueue(100, nil)
	q.push(ref{SpaceID: "s", NodeUUID: "back1"}, "image", PrioBackfill)
	q.push(ref{SpaceID: "s", NodeUUID: "recent1"}, "image", PrioRecent)
	q.push(ref{SpaceID: "s", NodeUUID: "back2"}, "image", PrioBackfill)
	q.push(ref{SpaceID: "s", NodeUUID: "demand1"}, "image", PrioOnDemand)
	q.push(ref{SpaceID: "s", NodeUUID: "recent2"}, "image", PrioRecent)
	q.push(ref{SpaceID: "s", NodeUUID: "vid"}, "video", PrioBackfill)
	// A queued backfill item that a client asks for jumps the queue.
	q.push(ref{SpaceID: "s", NodeUUID: "back2"}, "image", PrioOnDemand)

	var got []string
	for i := 0; i < 5; i++ {
		it, ok := q.pop("image")
		if !ok {
			t.Fatal("pop failed")
		}
		got = append(got, it.NodeUUID)
		q.done(it.ref)
	}
	want := []string{"back2", "demand1", "recent1", "recent2", "back1"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	if it, _ := q.pop("video"); it.NodeUUID != "vid" {
		t.Errorf("video queue gave %q", it.NodeUUID)
	}
}

func TestQueueDedupeAndRunning(t *testing.T) {
	q := newQueue(100, nil)
	r := ref{SpaceID: "s", NodeUUID: "a"}
	if !q.push(r, "image", PrioBackfill) || !q.push(r, "image", PrioBackfill) {
		t.Fatal("push failed")
	}
	if q.size() != 1 {
		t.Fatalf("size = %d, want 1", q.size())
	}
	it, _ := q.pop("image")
	if q.push(r, "image", PrioOnDemand) {
		t.Error("a running item must not be queued again")
	}
	q.done(it.ref)
	if !q.push(r, "image", PrioOnDemand) {
		t.Error("a finished item can be queued again")
	}
}

func TestQueueCapacityOnlyLimitsBackfill(t *testing.T) {
	q := newQueue(2, nil)
	q.push(ref{SpaceID: "s", NodeUUID: "1"}, "image", PrioBackfill)
	q.push(ref{SpaceID: "s", NodeUUID: "2"}, "image", PrioBackfill)
	if q.push(ref{SpaceID: "s", NodeUUID: "3"}, "image", PrioBackfill) {
		t.Error("backfill beyond capacity must be refused")
	}
	if !q.push(ref{SpaceID: "s", NodeUUID: "4"}, "image", PrioRecent) || !q.push(ref{SpaceID: "s", NodeUUID: "5"}, "image", PrioOnDemand) {
		t.Error("recent and on-demand work must always be accepted")
	}
}

func TestQueueIdleCallbackAndClose(t *testing.T) {
	idle := make(chan struct{}, 1)
	q := newQueue(10, func() { idle <- struct{}{} })
	q.push(ref{SpaceID: "s", NodeUUID: "a"}, "image", PrioBackfill)
	it, _ := q.pop("image")
	q.done(it.ref)
	select {
	case <-idle:
	case <-time.After(time.Second):
		t.Fatal("no idle signal when the queue drained")
	}
	done := make(chan bool)
	go func() { _, ok := q.pop("image"); done <- ok }()
	time.Sleep(20 * time.Millisecond)
	q.close()
	if ok := <-done; ok {
		t.Error("pop after close must report false")
	}
}

func TestKeyAndCachePaths(t *testing.T) {
	mt := time.Unix(1700000000, 123)
	big := make([]byte, 300<<10)
	for i := range big {
		big[i] = byte(i * 7)
	}
	k1, err := Key(bytesAt(big), int64(len(big)), mt)
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := Key(bytesAt(big), int64(len(big)), mt)
	if k1 != k2 || len(k1) != 32 {
		t.Fatalf("key not stable or wrong size: %q %q", k1, k2)
	}
	// Anything that changes the identity changes the key: mtime, size, head, tail; the middle is not read.
	if k, _ := Key(bytesAt(big), int64(len(big)), mt.Add(time.Nanosecond)); k == k1 {
		t.Error("mtime must be part of the key")
	}
	if k, _ := Key(bytesAt(big[:len(big)-1]), int64(len(big)-1), mt); k == k1 {
		t.Error("size must be part of the key")
	}
	mod := append([]byte(nil), big...)
	mod[5] ^= 1
	if k, _ := Key(bytesAt(mod), int64(len(mod)), mt); k == k1 {
		t.Error("head must be part of the key")
	}
	mod = append([]byte(nil), big...)
	mod[len(mod)-3] ^= 1
	if k, _ := Key(bytesAt(mod), int64(len(mod)), mt); k == k1 {
		t.Error("tail must be part of the key")
	}
	mod = append([]byte(nil), big...)
	mod[150<<10] ^= 1
	if k, _ := Key(bytesAt(mod), int64(len(mod)), mt); k != k1 {
		t.Error("the middle of a large file is deliberately not hashed")
	}
	if k, err := Key(bytesAt(nil), 0, mt); err != nil || k == "" {
		t.Errorf("empty file: %q %v", k, err)
	}
	if k, err := Key(bytesAt(big[:100]), 100, mt); err != nil || k == "" {
		t.Errorf("tiny file: %q %v", k, err)
	}

	dir := t.TempDir()
	c := NewCache(dir)
	want := filepath.Join(dir, "cache", "thumbs", k1[:2], k1+"-g.webp")
	if got := c.Path(k1); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
	if c.Has(k1) || c.Has("../../etc") || c.Has("zz") {
		t.Error("Has on an empty cache or an invalid key")
	}
	tmp, err := c.tempPath(k1)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(tmp) != filepath.Dir(want) {
		t.Errorf("temp file must sit next to the final one: %q", tmp)
	}
	if err := os.WriteFile(tmp, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(tmp, old, old)
	c.Sweep()
	if _, err := os.Stat(tmp); err == nil {
		t.Error("Sweep must remove old temporary files")
	}
	if err := os.WriteFile(want, []byte("webp"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !c.Has(k1) {
		t.Error("Has after write")
	}
}

type bytesAt []byte

func (b bytesAt) ReadAt(p []byte, off int64) (int, error) {
	if off >= int64(len(b)) {
		return 0, nil
	}
	n := copy(p, b[off:])
	return n, nil
}
