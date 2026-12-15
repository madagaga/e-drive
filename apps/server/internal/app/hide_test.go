package app

import (
	"sort"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/photos"
	"e-drive/internal/search"
)

func listedNames(t *testing.T, d *dedupEnv, spaceID, dir string, includeHidden bool) (names []string, l domain.Listing) {
	t.Helper()
	l, err := d.core.Spaces.BrowseWith(d.ctx, spaceID, dir, domain.BrowseOptions{IncludeHidden: includeHidden})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range l.Nodes {
		names = append(names, n.Name)
	}
	sort.Strings(names)
	return names, l
}

func equalNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestHiddenItemsInTheDriveListing(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{
		"plain.txt":      blob(1, 300),
		"flagged.txt":    blob(2, 300),
		".dotfile":       blob(3, 300),
		".dotdir/in.txt": blob(4, 300),
		"docs/x.txt":     blob(5, 300),
		"secret/in.txt":  blob(6, 300),
	})
	flagged := mustNode(t, d.core, sp.ID, "flagged.txt")
	secret := mustNode(t, d.core, sp.ID, "secret")
	for _, n := range []domain.Node{flagged, secret} {
		if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, n.UUID, true); err != nil {
			t.Fatal(err)
		}
	}

	// Default: a flagged file, a flagged folder and the dotfiles are left out.
	got, _ := listedNames(t, d, sp.ID, "", false)
	if want := []string{"docs", "plain.txt"}; !equalNames(got, want) {
		t.Fatalf("default listing = %v, want %v", got, want)
	}

	// include_hidden: everything is back, the hidden ones are reported.
	got, l := listedNames(t, d, sp.ID, "", true)
	if want := []string{".dotdir", ".dotfile", "docs", "flagged.txt", "plain.txt", "secret"}; !equalNames(got, want) {
		t.Fatalf("listing with hidden = %v, want %v", got, want)
	}
	for _, n := range l.Nodes {
		wantHidden := n.Name != "plain.txt" && n.Name != "docs"
		if l.Hidden[n.UUID] != wantHidden {
			t.Errorf("%s: hidden = %v, want %v", n.Name, l.Hidden[n.UUID], wantHidden)
		}
	}

	// Dotfiles are derived from the name: nothing is stored for them.
	if hidden, err := d.core.Dedup.ListHidden(d.ctx, 100); err != nil || len(hidden) != 2 {
		t.Fatalf("flagged nodes = %d (%v), want the 2 flagged ones only", len(hidden), err)
	}

	// The content of a hidden folder is still listed when asked for directly (the front never links there).
	if got, _ := listedNames(t, d, sp.ID, "secret", false); len(got) != 1 {
		t.Fatalf("content of the hidden folder = %v", got)
	}

	// Nothing was renamed or touched on disk.
	for _, rel := range []string{"flagged.txt", ".dotfile", "secret"} {
		if !exists(d.e.data+"/a", rel) {
			t.Errorf("%s is gone from the disk", rel)
		}
	}

	// Unhiding a folder brings it back.
	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, secret.UUID, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := listedNames(t, d, sp.ID, "", false); !equalNames(got, []string{"docs", "plain.txt", "secret"}) {
		t.Fatalf("after unhiding the folder: %v", got)
	}
}

func TestHiddenFolderHidesItsSubtreeEverywhere(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{
		"keep/holiday-0.jpg":            blob(1, 3000),
		"private/holiday-1.jpg":         blob(2, 3000),
		"private/deep/er/holiday-2.jpg": blob(3, 3000),
	})
	keep := makePhoto(t, d.core, sp, "keep/holiday-0.jpg", 1, 100, 100)
	p1 := makePhoto(t, d.core, sp, "private/holiday-1.jpg", 2, 100, 100)
	p2 := makePhoto(t, d.core, sp, "private/deep/er/holiday-2.jpg", 3, 100, 100)
	private := mustNode(t, d.core, sp.ID, "private")

	count := func() (timeline, hits int) {
		page, err := d.core.Photos.List(d.ctx, photos.Request{})
		if err != nil {
			t.Fatal(err)
		}
		res, err := d.core.Search.Search(d.ctx, search.Request{Query: "holiday"})
		if err != nil {
			t.Fatal(err)
		}
		return len(page.Items), len(res.Hits)
	}
	if tl, h := count(); tl != 3 || h != 3 {
		t.Fatalf("before: timeline %d, search %d", tl, h)
	}

	// An album and a favourite containing files of the folder, before it is hidden.
	al, err := d.core.Albums.Create(d.ctx, "trip", []domain.NodeRef{{SpaceID: sp.ID, NodeUUID: p1.UUID}, {SpaceID: sp.ID, NodeUUID: keep.UUID}})
	if err != nil {
		t.Fatal(err)
	}

	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, private.UUID, true); err != nil {
		t.Fatal(err)
	}
	if tl, h := count(); tl != 1 || h != 1 {
		t.Fatalf("hidden folder: timeline %d, search %d, want 1 and 1 (the subtree, however deep, is out)", tl, h)
	}
	_ = p2

	// Albums keep their hidden items.
	v, err := d.core.Albums.Get(d.ctx, al.ID)
	if err != nil || len(v.Items) != 2 {
		t.Fatalf("album after hiding: %d items, %v", len(v.Items), err)
	}

	// Unhiding restores everything.
	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, private.UUID, false); err != nil {
		t.Fatal(err)
	}
	if tl, h := count(); tl != 3 || h != 3 {
		t.Fatalf("unhidden: timeline %d, search %d", tl, h)
	}
}
