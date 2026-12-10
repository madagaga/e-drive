package photos_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/photos"
	"e-drive/internal/store/sqlite"
)

type fakeSpaces struct {
	domain.SpaceStore
	spaces []domain.Space
}

func (f *fakeSpaces) ListSpaces(context.Context) ([]domain.Space, error) { return f.spaces, nil }

func (f *fakeSpaces) GetSpace(_ context.Context, id string) (domain.Space, error) {
	for _, s := range f.spaces {
		if s.ID == id {
			return s, nil
		}
	}
	return domain.Space{}, domain.ErrNotFound
}

// entry is a media file added by a test.
type entry struct {
	space, uuid string
	taken       time.Time
}

type lib struct {
	t      *testing.T
	ctx    context.Context
	dbs    *sqlite.SpaceDBs
	spaces *fakeSpaces
	svc    *photos.FanOut
	stores map[string]domain.NodeStore
	roots  map[string]domain.Node
	alb    fakeAlbums
}

func newLib(t *testing.T, ids ...string) *lib {
	t.Helper()
	l := &lib{t: t, ctx: context.Background(), dbs: sqlite.NewSpaceDBs(), spaces: &fakeSpaces{},
		stores: map[string]domain.NodeStore{}, roots: map[string]domain.Node{}}
	dir := t.TempDir() // registered first, so removed after the databases are closed
	t.Cleanup(func() { _ = l.dbs.Close() })
	for _, id := range ids {
		sp := domain.Space{ID: id, Name: "space " + id, Status: domain.SpaceActive, DBPath: filepath.Join(dir, id+".db")}
		l.spaces.spaces = append(l.spaces.spaces, sp)
		ns, err := l.dbs.For(l.ctx, sp)
		if err != nil {
			t.Fatal(err)
		}
		l.stores[id] = ns
		if l.roots[id], err = ns.Root(l.ctx); err != nil {
			t.Fatal(err)
		}
	}
	l.svc = &photos.FanOut{Spaces: l.spaces, Nodes: l.dbs}
	return l
}

func (l *lib) folder(space string, parent *domain.Node, name string) domain.Node {
	l.t.Helper()
	p := l.roots[space]
	if parent != nil {
		p = *parent
	}
	n, _, err := l.stores[space].Upsert(l.ctx, domain.Node{ParentID: &p.ID, Kind: domain.KindFolder, Name: name})
	if err != nil {
		l.t.Fatal(err)
	}
	return n
}

// photo adds a processed media file (thumbnail done) captured at taken.
func (l *lib) photo(space string, parent *domain.Node, name string, taken time.Time) entry {
	l.t.Helper()
	return l.photoWith(space, parent, name, taken, nil)
}

// photoWith is photo with a chance to adjust the media row before it is stored.
func (l *lib) photoWith(space string, parent *domain.Node, name string, taken time.Time, mut func(*domain.MediaInfo)) entry {
	l.t.Helper()
	ns := l.stores[space]
	p := l.roots[space]
	if parent != nil {
		p = *parent
	}
	n, _, err := ns.Upsert(l.ctx, domain.Node{ParentID: &p.ID, Kind: domain.KindFile, Name: name, Size: 10, Mtime: time.Unix(1700000000, 0)})
	if err != nil {
		l.t.Fatal(err)
	}
	if _, err := ns.SyncMedia(l.ctx, domain.MediaOriginScan, time.Now()); err != nil {
		l.t.Fatal(err)
	}
	m, err := ns.GetMedia(l.ctx, n.UUID)
	if err != nil {
		l.t.Fatal(err)
	}
	t := taken.UTC()
	m.MetaDone, m.TakenAt, m.TakenSource, m.Width, m.Height = true, &t, domain.TakenExif, 400, 300
	m.ThumbStatus, m.ContentKey = domain.ThumbDone, "key-"+n.UUID
	if mut != nil {
		mut(&m)
	}
	if ok, err := ns.UpdateMedia(l.ctx, m); err != nil || !ok {
		l.t.Fatalf("update media: %v %v", ok, err)
	}
	return entry{space: space, uuid: n.UUID, taken: t}
}

// order sorts entries the way the timeline must: time descending, space id, uuid.
func order(es []entry) []entry {
	out := append([]entry(nil), es...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if !a.taken.Equal(b.taken) {
			return a.taken.After(b.taken)
		}
		if a.space != b.space {
			return a.space < b.space
		}
		return a.uuid < b.uuid
	})
	return out
}

func keys(items []photos.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.SpaceID+"/"+it.Node.UUID)
	}
	return out
}

func entryKeys(es []entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.space+"/"+e.uuid)
	}
	return out
}

func equal(a, b []string) bool {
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

// all pages through the whole timeline.
func (l *lib) all(limit int) []photos.Item {
	l.t.Helper()
	var out []photos.Item
	cur := ""
	for i := 0; i < 1000; i++ {
		pg, err := l.svc.List(l.ctx, photos.Request{Cursor: cur, Limit: limit})
		if err != nil {
			l.t.Fatal(err)
		}
		out = append(out, pg.Items...)
		if pg.NextCursor == "" {
			return out
		}
		cur = pg.NextCursor
	}
	l.t.Fatal("paging does not end")
	return nil
}

var day = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func TestMergeOrderWithEqualTimestamps(t *testing.T) {
	l := newLib(t, "a", "b", "c")
	var es []entry
	for i := 0; i < 4; i++ {
		ts := day.Add(-time.Duration(i/2) * time.Hour) // pairs of equal times, in every space
		for _, sp := range []string{"c", "a", "b"} {
			es = append(es, l.photo(sp, nil, fmt.Sprintf("p%d.jpg", i), ts))
		}
	}
	want := entryKeys(order(es))
	for _, limit := range []int{1, 2, 5, 100} {
		if got := keys(l.all(limit)); !equal(got, want) {
			t.Fatalf("limit %d: order\n got %v\nwant %v", limit, got, want)
		}
	}
}

func TestCursorStableWhileMediaArrive(t *testing.T) {
	l := newLib(t, "a", "b")
	var es []entry
	for i := 0; i < 12; i++ {
		es = append(es, l.photo([]string{"a", "b"}[i%2], nil, fmt.Sprintf("p%d.jpg", i), day.Add(-time.Duration(i/3)*time.Minute)))
	}
	want := entryKeys(order(es))

	var got []string
	cur := ""
	for page := 0; ; page++ {
		pg, err := l.svc.List(l.ctx, photos.Request{Cursor: cur, Limit: 4})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, keys(pg.Items)...)
		if page == 0 {
			// New media arrive between two pages: one newer than everything, one older than everything,
			// and one sharing the timestamp of the cursor entry.
			l.photo("a", nil, "new.jpg", day.Add(time.Hour))
			l.photo("b", nil, "old.jpg", day.Add(-time.Hour))
			last := pg.Items[len(pg.Items)-1]
			l.photo("b", nil, "tie.jpg", *last.Info.TakenAt)
		}
		if pg.NextCursor == "" {
			break
		}
		cur = pg.NextCursor
	}
	seen := map[string]bool{}
	for _, k := range got {
		if seen[k] {
			t.Fatalf("duplicate %s in %v", k, got)
		}
		seen[k] = true
	}
	for _, k := range want {
		if !seen[k] {
			t.Fatalf("entry %s missing from %v", k, got)
		}
	}
}

func TestBeforeJumps(t *testing.T) {
	l := newLib(t, "a", "b")
	var es []entry
	for i := 0; i < 6; i++ {
		es = append(es, l.photo([]string{"a", "b"}[i%2], nil, fmt.Sprintf("p%d.jpg", i), time.Date(2026, time.Month(12-i), 15, 12, 0, 0, 0, time.UTC)))
	}
	// Strictly before 15 Oct 12:00: the entries from September on (Oct 15 itself is excluded).
	cut := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	pg, err := l.svc.List(l.ctx, photos.Request{Before: &cut, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var want []entry
	for _, e := range order(es) {
		if e.taken.Before(cut) {
			want = append(want, e)
		}
	}
	if len(want) != 3 || !equal(keys(pg.Items), entryKeys(want)) {
		t.Fatalf("before: got %v, want %v", keys(pg.Items), entryKeys(want))
	}
	// Paging continues from there with the cursor.
	pg1, _ := l.svc.List(l.ctx, photos.Request{Before: &cut, Limit: 2})
	pg2, err := l.svc.List(l.ctx, photos.Request{Cursor: pg1.NextCursor, Limit: 2})
	if err != nil || !equal(append(keys(pg1.Items), keys(pg2.Items)...), entryKeys(want)) || pg2.NextCursor != "" {
		t.Fatalf("paging after a jump: %v %v %q", keys(pg2.Items), err, pg2.NextCursor)
	}
}

func TestInvalidCursor(t *testing.T) {
	l := newLib(t, "a")
	for _, c := range []string{"!!", "e30", "bm90LWpzb24"} {
		if _, err := l.svc.List(l.ctx, photos.Request{Cursor: c}); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("cursor %q: err = %v, want ErrInvalid", c, err)
		}
	}
}

func TestHiddenFoldersAndTombstonesExcluded(t *testing.T) {
	l := newLib(t, "a")
	vis := l.folder("a", nil, "Trips")
	hid := l.folder("a", nil, ".cache")
	deep := l.folder("a", &hid, "thumbs")
	gone := l.folder("a", nil, "Deleted")
	keep := l.photo("a", &vis, "ok.jpg", day)
	l.photo("a", &hid, "h1.jpg", day.Add(-time.Minute))
	l.photo("a", &deep, "h2.jpg", day.Add(-2*time.Minute))
	l.photo("a", nil, ".hidden.jpg", day.Add(-3*time.Minute))
	l.photo("a", &gone, "g.jpg", day.Add(-4*time.Minute))
	// A tombstoned folder hides what is below it, although those nodes are not tombstoned themselves.
	if err := l.stores["a"].MarkMissing(l.ctx, []int64{gone.ID}, time.Now()); err != nil {
		t.Fatal(err)
	}
	items := l.all(10)
	if len(items) != 1 || items[0].Node.UUID != keep.uuid {
		t.Fatalf("items = %v, want only %s", keys(items), keep.uuid)
	}
	if items[0].Path != "Trips/ok.jpg" {
		t.Errorf("path = %q", items[0].Path)
	}
	sum, err := l.svc.Summary(l.ctx, 0, photos.Filter{})
	if err != nil || sum.Total != 1 {
		t.Fatalf("summary = %+v, %v; want total 1", sum, err)
	}
}

func TestSummaryCountsAndPending(t *testing.T) {
	l := newLib(t, "a", "b")
	l.photo("a", nil, "1.jpg", time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC))
	l.photo("b", nil, "2.jpg", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	l.photo("b", nil, "3.jpg", time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
	l.photo("a", nil, "4.jpg", time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC))
	// A file that is not processed yet: pending, but not in the timeline.
	ns := l.stores["a"]
	rootID := l.roots["a"].ID
	if _, _, err := ns.Upsert(l.ctx, domain.Node{ParentID: &rootID, Kind: domain.KindFile, Name: "new.png", Size: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := ns.SyncMedia(l.ctx, domain.MediaOriginScan, time.Now()); err != nil {
		t.Fatal(err)
	}
	s, err := l.svc.Summary(l.ctx, 0, photos.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	want := []photos.MonthCount{{Year: 2026, Month: 12, Count: 3}, {Year: 2025, Month: 1, Count: 1}}
	if s.Total != 4 || s.Indexing != 1 || s.ThumbPending != 0 || len(s.Months) != 2 || s.Months[0] != want[0] || s.Months[1] != want[1] {
		t.Fatalf("summary = %+v, want months %v, total 4, pending 1", s, want)
	}
	if items := l.all(10); len(items) != 4 {
		t.Errorf("the unprocessed file must not be listed, got %d items", len(items))
	}
}

func TestSummaryTimeZone(t *testing.T) {
	l := newLib(t, "a", "b")
	l.photo("a", nil, "1.jpg", time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC))
	l.photo("b", nil, "2.jpg", time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		tz   int
		want []photos.MonthCount
	}{
		{0, []photos.MonthCount{{Year: 2027, Month: 1, Count: 1}, {Year: 2026, Month: 12, Count: 1}}},
		{120, []photos.MonthCount{{Year: 2027, Month: 1, Count: 2}}}, // 23:00 UTC is already January at UTC+2
		{-300, []photos.MonthCount{{Year: 2027, Month: 1, Count: 1}, {Year: 2026, Month: 12, Count: 1}}},
	} {
		s, err := l.svc.Summary(l.ctx, tc.tz, photos.Filter{})
		if err != nil || len(s.Months) != len(tc.want) {
			t.Fatalf("tz %d: %+v, %v; want %v", tc.tz, s, err, tc.want)
		}
		for i := range tc.want {
			if s.Months[i] != tc.want[i] {
				t.Errorf("tz %d: months = %v, want %v", tc.tz, s.Months, tc.want)
			}
		}
	}
}

func TestOfflineSpaceSkipped(t *testing.T) {
	l := newLib(t, "a", "b")
	l.photo("a", nil, "1.jpg", day)
	l.photo("b", nil, "2.jpg", day)
	l.spaces.spaces[1].Status = domain.SpaceOffline
	pg, err := l.svc.List(l.ctx, photos.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.Items) != 1 || pg.Items[0].SpaceID != "a" || len(pg.Skipped) != 1 || pg.Skipped[0].SpaceID != "b" || pg.Skipped[0].Reason != domain.SpaceOffline {
		t.Fatalf("page = %+v", pg)
	}
	s, err := l.svc.Summary(l.ctx, 0, photos.Filter{})
	if err != nil || s.Total != 1 || len(s.Skipped) != 1 {
		t.Fatalf("summary = %+v, %v", s, err)
	}
}

func TestListAndSummaryFilterByFolder(t *testing.T) {
	l := newLib(t, "a", "b")
	trips := l.folder("a", nil, "Trips")
	deep := l.folder("a", &trips, "2024")
	l.photo("a", nil, "root.jpg", time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	t1 := l.photo("a", &trips, "t1.jpg", time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC))
	t2 := l.photo("a", &trips, "t2.jpg", time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	l.photo("a", &deep, "deeper.jpg", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)) // not directly in Trips
	l.photo("b", nil, "b.jpg", time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))

	folder := "/Trips"
	page, err := l.svc.List(l.ctx, photos.Request{Space: "a", Folder: &folder})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].Node.UUID != t1.uuid || page.Items[1].Node.UUID != t2.uuid {
		t.Fatalf("folder page = %+v", page.Items)
	}
	root := ""
	if page, err = l.svc.List(l.ctx, photos.Request{Space: "a", Folder: &root}); err != nil || len(page.Items) != 1 || page.Items[0].Path != "root.jpg" {
		t.Fatalf("root folder page = %+v, %v", page.Items, err)
	}
	// A space alone restricts to that space.
	if page, err = l.svc.List(l.ctx, photos.Request{Space: "b"}); err != nil || len(page.Items) != 1 {
		t.Fatalf("space page = %+v, %v", page.Items, err)
	}
	s, err := l.svc.Summary(l.ctx, 0, photos.Filter{Space: "a", Folder: &folder})
	if err != nil || s.Total != 2 || len(s.Months) != 2 {
		t.Fatalf("folder summary = %+v, %v", s, err)
	}
	missing := "/Nope"
	if _, err = l.svc.List(l.ctx, photos.Request{Space: "a", Folder: &missing}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing folder: %v, want ErrNotFound", err)
	}
	if _, err = l.svc.List(l.ctx, photos.Request{Folder: &folder}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("folder without space: %v, want ErrInvalid", err)
	}
}

func TestFolderAlbums(t *testing.T) {
	l := newLib(t, "a", "b")
	trips := l.folder("a", nil, "Trips")
	hidden := l.folder("a", nil, ".cache")
	l.folder("a", nil, "Empty")
	old := l.photo("a", &trips, "old.jpg", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	newest := l.photo("a", &trips, "new.jpg", time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC))
	l.photo("a", &hidden, "h.jpg", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	l.photo("b", nil, "b.jpg", time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))
	_ = old

	got, skipped, err := l.svc.Folders(l.ctx)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("folders: %v, skipped %v", err, skipped)
	}
	if len(got) != 2 {
		t.Fatalf("got %d folder albums, want 2 (hidden and empty folders excluded): %+v", len(got), got)
	}
	// The root of space b was updated last: first.
	if got[0].SpaceID != "b" || got[0].Path != "" || got[0].Count != 1 {
		t.Errorf("first = %+v", got[0])
	}
	tr := got[1]
	if tr.SpaceID != "a" || tr.Path != "Trips" || tr.Count != 2 || tr.Cover.Node.UUID != newest.uuid {
		t.Errorf("Trips album = %+v", tr)
	}
	if !tr.First.Equal(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)) || !tr.Last.Equal(time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("range = %v .. %v", tr.First, tr.Last)
	}
}
