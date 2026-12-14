package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestNonceInsertOrFailAndPrune(t *testing.T) {
	ctx := context.Background()
	s := openNotifStore(t)
	exp := t0.Add(6 * time.Minute)
	if ok, err := s.RememberNonce(ctx, "peer", "n1", exp); err != nil || !ok {
		t.Fatalf("first = %v %v", ok, err)
	}
	if ok, err := s.RememberNonce(ctx, "peer", "n1", exp); err != nil || ok {
		t.Fatalf("replay = %v %v", ok, err)
	}
	if ok, _ := s.RememberNonce(ctx, "other", "n1", exp); !ok { // the nonce is per key
		t.Fatal("same nonce of another key refused")
	}
	if ok, _ := s.RememberNonce(ctx, "peer", "n2", exp.Add(time.Hour)); !ok {
		t.Fatal("second nonce refused")
	}
	if n, err := s.PruneNonces(ctx, exp.Add(time.Minute)); err != nil || n != 2 {
		t.Fatalf("pruned = %d %v", n, err)
	}
	if ok, _ := s.RememberNonce(ctx, "peer", "n2", exp); ok {
		t.Fatal("a live nonce was pruned")
	}
}

func TestCopyJobsStore(t *testing.T) {
	ctx := context.Background()
	s := openNotifStore(t)
	mk := func(id, state string, at time.Time, fin *time.Time) domain.CopyJob {
		return domain.CopyJob{ID: id, DiskID: "d", Paths: []string{"", "a b/c"}, SpaceID: "s", DestPath: "in", State: state, Started: at, Updated: at, Finished: fin}
	}
	done := t0.Add(time.Hour)
	for _, j := range []domain.CopyJob{
		mk("a", domain.CopyDone, t0, &done),
		mk("b", domain.CopyRunning, t0.Add(time.Minute), nil),
		mk("c", domain.CopyQueued, t0.Add(2*time.Minute), nil),
	} {
		if err := s.CreateCopyJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListCopyJobs(ctx, 10)
	if err != nil || len(list) != 3 || list[0].ID != "c" || list[2].ID != "a" {
		t.Fatalf("list = %+v %v", list, err)
	}
	if un, err := s.UnfinishedCopyJobs(ctx); err != nil || len(un) != 2 || un[0].ID != "b" {
		t.Fatalf("unfinished = %+v %v", un, err)
	}
	b, _ := s.GetCopyJob(ctx, "b")
	if len(b.Paths) != 2 || b.Paths[1] != "a b/c" {
		t.Fatalf("paths = %v", b.Paths)
	}
	fin := t0.Add(3 * time.Hour)
	b.State, b.Files, b.Bytes, b.Error, b.Finished, b.Updated = domain.CopyFailed, 3, 99, "boom", &fin, fin
	if err := s.UpdateCopyJob(ctx, b); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetCopyJob(ctx, "b"); got.State != domain.CopyFailed || got.Files != 3 || got.Bytes != 99 || got.Error != "boom" || got.Finished == nil {
		t.Fatalf("updated = %+v", got)
	}
	if err := s.UpdateCopyJob(ctx, mk("zz", domain.CopyDone, t0, nil)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("update unknown: %v", err)
	}
	// Only finished jobs older than the cutoff go; an unfinished job never does.
	if n, err := s.PruneCopyJobs(ctx, t0.Add(2*time.Hour)); err != nil || n != 1 {
		t.Fatalf("pruned = %d %v", n, err)
	}
	if _, err := s.GetCopyJob(ctx, "a"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a still there: %v", err)
	}
	if n, _ := s.PruneCopyJobs(ctx, t0.Add(100*time.Hour)); n != 1 { // b, finished at +3h
		t.Fatalf("second prune = %d", n)
	}
	if _, err := s.GetCopyJob(ctx, "c"); err != nil {
		t.Fatalf("an unfinished job was pruned: %v", err)
	}
}
