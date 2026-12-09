package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestSyncMedia(t *testing.T) {
	ctx := context.Background()
	db, err := OpenSpaceDB(ctx, filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	root, err := db.Root(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mt := time.Unix(1700000000, 0)
	add := func(name string, size int64, mtime time.Time) domain.Node {
		n, _, err := db.Upsert(ctx, domain.Node{ParentID: &root.ID, Kind: domain.KindFile, Name: name, Size: size, Mtime: mtime})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	photo := add("Photo.JPG", 10, mt) // extension case does not matter
	video := add("clip.mov", 20, mt)
	add("notes.txt", 5, mt)
	add("noext", 5, mt)
	now := time.Now()

	n, err := db.SyncMedia(ctx, domain.MediaOriginBackfill, now)
	if err != nil || n != 2 {
		t.Fatalf("first sync = %d, %v; want 2", n, err)
	}
	if n, _ := db.SyncMedia(ctx, domain.MediaOriginScan, now); n != 0 {
		t.Errorf("second sync = %d, want 0 (idempotent)", n)
	}
	m, err := db.GetMedia(ctx, photo.UUID)
	if err != nil || m.Kind != domain.MediaImage || m.Mime != "image/jpeg" || m.ThumbStatus != domain.ThumbPending ||
		m.Origin != domain.MediaOriginBackfill || m.FileSize != 10 {
		t.Fatalf("photo row = %+v, %v", m, err)
	}
	if v, _ := db.GetMedia(ctx, video.UUID); v.Kind != domain.MediaVideo {
		t.Errorf("video row = %+v", v)
	}

	// Processing writes the results, guarded by the size and mtime the worker saw.
	lat, lon := 48.85, 2.35
	taken := mt.UTC()
	res := m
	res.MetaDone, res.TakenAt, res.TakenSource, res.Width, res.Height, res.Orientation = true, &taken, domain.TakenExif, 640, 480, 6
	res.CameraMake, res.CameraModel, res.GPSLat, res.GPSLon = "Cam", "One", &lat, &lon
	res.ThumbStatus, res.ContentKey = domain.ThumbDone, "0123456789abcdef"
	stale := res
	stale.FileSize = 99
	if ok, err := db.UpdateMedia(ctx, stale); err != nil || ok {
		t.Errorf("update with a stale guard = %v, %v; want no-op", ok, err)
	}
	if ok, err := db.UpdateMedia(ctx, res); err != nil || !ok {
		t.Fatalf("update = %v, %v", ok, err)
	}
	got, _ := db.GetMedia(ctx, photo.UUID)
	if !got.MetaDone || got.Width != 640 || got.Orientation != 6 || got.CameraModel != "One" || got.GPSLat == nil || *got.GPSLat != lat ||
		!got.HasThumb() || got.TakenAt == nil || !got.TakenAt.Equal(taken) {
		t.Errorf("row after update = %+v", got)
	}

	// Pending rows: the video only (the photo is done).
	pend, err := db.ListPendingMedia(ctx, 10)
	if err != nil || len(pend) != 1 || pend[0].NodeUUID != video.UUID {
		t.Fatalf("pending = %+v, %v", pend, err)
	}
	// A tombstoned node is not listed as work.
	if err := db.MarkMissing(ctx, []int64{video.ID}, now); err != nil {
		t.Fatal(err)
	}
	if pend, _ := db.ListPendingMedia(ctx, 10); len(pend) != 0 {
		t.Errorf("tombstoned file listed as pending: %+v", pend)
	}
	in, err := db.MediaIn(ctx, root.ID)
	if err != nil || len(in) != 1 || in[photo.UUID].Kind != domain.MediaImage {
		t.Errorf("MediaIn = %+v, %v (visible nodes only)", in, err)
	}

	// A changed file goes back to pending with its metadata and thumbnail dropped.
	add("Photo.JPG", 11, mt.Add(time.Second))
	if n, err := db.SyncMedia(ctx, domain.MediaOriginScan, now); err != nil || n != 1 {
		t.Fatalf("sync after change = %d, %v", n, err)
	}
	got, _ = db.GetMedia(ctx, photo.UUID)
	if got.ThumbStatus != domain.ThumbPending || got.MetaDone || got.ContentKey != "" || got.FileSize != 11 || got.Origin != domain.MediaOriginScan {
		t.Errorf("row after change = %+v", got)
	}

	// Rows of deleted nodes are dropped.
	if err := db.DeleteMany(ctx, []int64{photo.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SyncMedia(ctx, domain.MediaOriginScan, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetMedia(ctx, photo.UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("row of a deleted node: %v, want ErrNotFound", err)
	}
}

func TestRetryUnsupportedMedia(t *testing.T) {
	ctx := context.Background()
	db, err := OpenSpaceDB(ctx, filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	root, _ := db.Root(ctx)
	mt := time.Unix(1700000000, 0)
	mk := func(name string) domain.MediaInfo {
		if _, _, err := db.Upsert(ctx, domain.Node{ParentID: &root.ID, Kind: domain.KindFile, Name: name, Size: 1, Mtime: mt}); err != nil {
			t.Fatal(err)
		}
		return domain.MediaInfo{}
	}
	mk("a.jpg")
	mk("b.heic")
	if _, err := db.SyncMedia(ctx, domain.MediaOriginBackfill, time.Now()); err != nil {
		t.Fatal(err)
	}
	pend, _ := db.ListPendingMedia(ctx, 10)
	for _, p := range pend {
		p.ThumbStatus = domain.ThumbUnsupported
		p.ThumbError = "tool: no vips"
		if p.Mime == "image/heic" {
			p.ThumbError = "format: cannot decode" // a format problem is not fixed by installing a tool
		}
		if ok, err := db.UpdateMedia(ctx, p); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	if n, err := db.RetryUnsupportedMedia(ctx, domain.MediaImage); err != nil || n != 1 {
		t.Fatalf("retry = %d, %v; want 1", n, err)
	}
	if n, _ := db.RetryUnsupportedMedia(ctx, domain.MediaVideo); n != 0 {
		t.Errorf("retry of videos = %d, want 0", n)
	}
}
