package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

// firstFile returns the uuid of a file at the root of a space.
func firstFile(t *testing.T, core *Core, spaceID string) string {
	t.Helper()
	nodes, err := core.Spaces.ListNodes(context.Background(), spaceID, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.Kind == domain.KindFile {
			return n.UUID
		}
	}
	t.Fatalf("no file in space %s", spaceID)
	return ""
}

func TestRemoveOfflineSpace(t *testing.T) {
	ctx := context.Background()
	core, s1, root1, s2, root2 := twoSpaces(t)
	writeFile(t, root2, "keep.txt", "keep")
	mustScan(t, core, s2.ID, domain.ScanRequest{Recursive: true})
	n1, n2 := firstFile(t, core, s1.ID), firstFile(t, core, s2.ID)
	now := time.Now().UTC()

	// References to both spaces: an album whose cover is in s1, favourites, links, a move job, a review.
	ref1, ref2 := domain.NodeRef{SpaceID: s1.ID, NodeUUID: n1}, domain.NodeRef{SpaceID: s2.ID, NodeUUID: n2}
	if err := core.Store.CreateAlbum(ctx, domain.Album{ID: "alb", Name: "mixed", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Store.AddAlbumItems(ctx, "alb", []domain.NodeRef{ref1, ref2}, now); err != nil {
		t.Fatal(err)
	}
	if err := core.Store.SetAlbumCover(ctx, "alb", &ref1, now); err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.SetFavorite(ctx, s1.ID, n1); err != nil {
		t.Fatal(err)
	}
	for i, ref := range []domain.NodeRef{ref1, ref2} {
		err := core.Store.CreateLink(ctx, domain.Link{ID: "l" + string(rune('1'+i)), TokenHash: "h" + string(rune('1'+i)), SpaceID: ref.SpaceID,
			NodeUUID: ref.NodeUUID, Kind: domain.KindFile, Name: "f", ExpiresAt: now.Add(time.Hour), AllowDownload: true, CreatedAt: now, Role: domain.RoleViewer})
		if err != nil {
			t.Fatal(err)
		}
	}
	for id, dst := range map[string]string{"m1": s2.ID, "m2": s1.ID} { // a job from s1, a job to s1
		src := s1.ID
		if dst == s1.ID {
			src = s2.ID
		}
		if err := core.Store.CreateMoveJob(ctx, domain.MoveJob{ID: id, SrcSpaceID: src, DestSpaceID: dst, State: domain.MoveDone, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := core.Store.AddDuplicateReview(ctx, "exact", []domain.NodeRef{ref1, ref2}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.SetReceivingFolder(ctx, space.ReceivingConfig{Enabled: true, SpaceID: s1.ID, Path: "Inbox"}); err != nil {
		t.Fatal(err)
	}

	// An online space is refused, and nothing changes.
	if err := core.Spaces.Remove(ctx, s1.ID); !errors.Is(err, domain.ErrSpaceOnline) {
		t.Fatalf("online space: err = %v, want ErrSpaceOnline", err)
	}
	if _, err := core.Spaces.Get(ctx, s1.ID); err != nil {
		t.Fatalf("the space must still exist: %v", err)
	}
	if err := core.Spaces.Remove(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown space: %v", err)
	}

	if err := core.Store.SetSpaceStatus(ctx, s1.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.Remove(ctx, s1.ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	if _, err := core.Spaces.Get(ctx, s1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("space still there: %v", err)
	}
	if _, err := os.Stat(s1.DBPath); !os.IsNotExist(err) {
		t.Fatalf("the space database must be deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root1, "f1.txt")); err != nil {
		t.Fatalf("a file of the space was touched: %v", err)
	}
	items, err := core.Store.AlbumItems(ctx, "alb")
	if err != nil || len(items) != 1 || items[0].NodeRef != ref2 {
		t.Fatalf("album items = %+v, %v", items, err)
	}
	if a, err := core.Store.GetAlbum(ctx, "alb"); err != nil || a.Cover != nil || a.Count != 1 {
		t.Fatalf("album = %+v, %v (cover must be cleared)", a, err)
	}
	links, err := core.Store.ListLinks(ctx)
	if err != nil || len(links) != 1 || links[0].SpaceID != s2.ID {
		t.Fatalf("links = %+v, %v", links, err)
	}
	if jobs, err := core.Store.ListMoveJobs(ctx, 10); err != nil || len(jobs) != 0 {
		t.Fatalf("move jobs = %+v, %v", jobs, err)
	}
	if info, err := core.Spaces.ReceivingFolder(ctx); err != nil || info.Enabled || info.SpaceID != "" {
		t.Fatalf("receiving setting = %+v, %v", info, err)
	}

	// The other space is untouched.
	if _, err := core.Spaces.Get(ctx, s2.ID); err != nil {
		t.Fatalf("other space: %v", err)
	}
	nodes, err := core.Spaces.ListNodes(ctx, s2.ID, "")
	if err != nil || len(nodes) == 0 {
		t.Fatalf("other space index = %+v, %v", nodes, err)
	}
	if _, err := os.Stat(filepath.Join(root2, "keep.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveSpaceKeepsReceivingSettingOfAnotherSpace(t *testing.T) {
	ctx := context.Background()
	core, s1, _, s2, _ := twoSpaces(t)
	if _, err := core.Spaces.SetReceivingFolder(ctx, space.ReceivingConfig{Enabled: true, SpaceID: s2.ID, Path: ""}); err != nil {
		t.Fatal(err)
	}
	if err := core.Store.SetSpaceStatus(ctx, s1.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.Remove(ctx, s1.ID); err != nil {
		t.Fatal(err)
	}
	if info, err := core.Spaces.ReceivingFolder(ctx); err != nil || !info.Enabled || info.SpaceID != s2.ID {
		t.Fatalf("receiving setting = %+v, %v", info, err)
	}
}