package media

import (
	"runtime"
	"testing"

	"e-drive/internal/domain"
)

func TestDrainedOnlyWhenTheQueueIsEmpty(t *testing.T) {
	var got []string
	s := New(Config{StateDir: t.TempDir(), Drained: func(id string) { got = append(got, id) }})

	r := ref{SpaceID: "a", NodeUUID: "n1"}
	s.q.push(r, domain.MediaImage, PrioBackfill)
	s.touched["a"] = struct{}{}
	s.notifyDrained()
	if len(got) != 0 {
		t.Fatalf("drained while work is queued: %v", got)
	}

	it, ok := s.q.pop(domain.MediaImage)
	if !ok {
		t.Fatal("pop failed")
	}
	s.notifyDrained()
	if len(got) != 0 {
		t.Fatalf("drained while work is running: %v", got)
	}

	s.q.done(it.ref)
	s.notifyDrained()
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("drained = %v, want [a]", got)
	}
	s.notifyDrained()
	if len(got) != 1 {
		t.Fatalf("drained twice for the same batch: %v", got)
	}
}

func TestDefaultWorkersFollowGOMAXPROCS(t *testing.T) {
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)
	if s := New(Config{StateDir: t.TempDir()}); s.cfg.Workers != 1 {
		t.Fatalf("workers = %d with GOMAXPROCS 1", s.cfg.Workers)
	}
	runtime.GOMAXPROCS(8)
	if s := New(Config{StateDir: t.TempDir()}); s.cfg.Workers != 4 {
		t.Fatalf("workers = %d with GOMAXPROCS 8", s.cfg.Workers)
	}
}
