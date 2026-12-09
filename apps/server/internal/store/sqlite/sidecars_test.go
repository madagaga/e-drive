package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
)

// TestSidecarPrecedence checks the capture time of a media row: the metadata of the file wins over the sidecar, the
// sidecar wins over the file time, whichever of the processing and the sidecar comes first.
func TestSidecarPrecedence(t *testing.T) {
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
	mtime := time.Unix(1500000000, 0).UTC()
	exif := time.Unix(1400000000, 0).UTC()
	sidecarTime := time.Unix(1590000000, 0).UTC()
	lat, lon := 48.85, 2.35
	var nodes []domain.Node
	for _, name := range []string{"before.jpg", "after.jpg", "exif.jpg", "none.jpg", "gone.jpg"} {
		n, _, err := db.Upsert(ctx, domain.Node{ParentID: &root.ID, Kind: domain.KindFile, Name: name, Size: 10, Mtime: mtime})
		if err != nil {
			t.Fatal(err)
		}
		nodes = append(nodes, n)
	}
	if _, err := db.SyncMedia(ctx, domain.MediaOriginUpload, time.Now()); err != nil {
		t.Fatal(err)
	}
	sc := func(uuid string) domain.Sidecar {
		return domain.Sidecar{NodeUUID: uuid, TakenAt: &sidecarTime, GPSLat: &lat, GPSLon: &lon, Description: "d"}
	}
	process := func(n domain.Node, taken time.Time, source string) {
		m, err := db.GetMedia(ctx, n.UUID)
		if err != nil {
			t.Fatal(err)
		}
		m.MetaDone, m.TakenAt, m.TakenSource, m.ThumbStatus = true, &taken, source, domain.ThumbDone
		if ok, err := db.UpdateMedia(ctx, m); err != nil || !ok {
			t.Fatalf("UpdateMedia = %v, %v", ok, err)
		}
	}
	check := func(name string, n domain.Node, source string, taken time.Time, gps bool) {
		t.Helper()
		m, err := db.GetMedia(ctx, n.UUID)
		if err != nil {
			t.Fatal(err)
		}
		if m.TakenSource != source || m.TakenAt == nil || !m.TakenAt.Equal(taken) || (m.GPSLat != nil) != gps {
			t.Errorf("%s: taken %v from %q, position %v; want %v from %q, position %v", name, m.TakenAt, m.TakenSource, m.GPSLat, taken, source, gps)
		}
	}

	// The sidecar is stored before the file is processed: the processing applies it.
	if err := db.SetSidecar(ctx, sc(nodes[0].UUID)); err != nil {
		t.Fatal(err)
	}
	process(nodes[0], mtime, domain.TakenFile)
	check("sidecar first", nodes[0], domain.TakenSidecar, sidecarTime, true)

	// The sidecar comes after: it replaces the file time of a processed row.
	process(nodes[1], mtime, domain.TakenFile)
	check("processed first", nodes[1], domain.TakenFile, mtime, false)
	if err := db.SetSidecar(ctx, sc(nodes[1].UUID)); err != nil {
		t.Fatal(err)
	}
	check("sidecar after", nodes[1], domain.TakenSidecar, sidecarTime, true)

	// EXIF wins, in both orders; the position of the sidecar fills what the file lacks.
	process(nodes[2], exif, domain.TakenExif)
	if err := db.SetSidecar(ctx, sc(nodes[2].UUID)); err != nil {
		t.Fatal(err)
	}
	check("exif", nodes[2], domain.TakenExif, exif, true)
	process(nodes[2], exif, domain.TakenExif) // processed again
	check("exif again", nodes[2], domain.TakenExif, exif, true)

	// Without a sidecar nothing changes.
	process(nodes[3], mtime, domain.TakenFile)
	check("no sidecar", nodes[3], domain.TakenFile, mtime, false)

	got, err := db.GetSidecar(ctx, nodes[0].UUID)
	if err != nil || got.Description != "d" || got.TakenAt == nil || !got.TakenAt.Equal(sidecarTime) || got.GPSLat == nil || *got.GPSLat != lat || got.Source != "takeout" {
		t.Errorf("GetSidecar = %+v, %v", got, err)
	}
	if _, err := db.GetSidecar(ctx, nodes[3].UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetSidecar without one: %v", err)
	}

	// A sidecar that states only a description changes no date.
	if err := db.SetSidecar(ctx, domain.Sidecar{NodeUUID: nodes[3].UUID, Description: "only text"}); err != nil {
		t.Fatal(err)
	}
	check("description only", nodes[3], domain.TakenFile, mtime, false)

	// The sidecar of a file that is gone is dropped by the next sync.
	if err := db.SetSidecar(ctx, sc(nodes[4].UUID)); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteMany(ctx, []int64{nodes[4].ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SyncMedia(ctx, domain.MediaOriginScan, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetSidecar(ctx, nodes[4].UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the sidecar of a deleted file was kept: %v", err)
	}
}
