package photos_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/photos"
)

type fakeAlbums struct {
	domain.AlbumStore
	items map[string][]domain.NodeRef
}

func (f fakeAlbums) GetAlbum(_ context.Context, id string) (domain.Album, error) {
	if _, ok := f.items[id]; !ok {
		return domain.Album{}, domain.ErrNotFound
	}
	return domain.Album{ID: id}, nil
}

func (f fakeAlbums) AlbumItems(_ context.Context, id string) ([]domain.AlbumItem, error) {
	var out []domain.AlbumItem
	for i, r := range f.items[id] {
		out = append(out, domain.AlbumItem{NodeRef: r, Position: i})
	}
	return out, nil
}

// albums gives the service a fake album store, filled by the test through l.alb.items.
func (l *lib) albums() {
	l.alb = fakeAlbums{items: map[string][]domain.NodeRef{}}
	l.svc.Albums = l.alb
}

func camera(maker, model string) func(*domain.MediaInfo) {
	return func(m *domain.MediaInfo) { m.CameraMake, m.CameraModel = maker, model }
}

func video(m *domain.MediaInfo) { m.Kind, m.Mime = domain.MediaVideo, "video/mp4" }

// all pages through the timeline of a request.
func (l *lib) allOf(req photos.Request) []photos.Item {
	l.t.Helper()
	var out []photos.Item
	for i := 0; i < 1000; i++ {
		pg, err := l.svc.List(l.ctx, req)
		if err != nil {
			l.t.Fatal(err)
		}
		out = append(out, pg.Items...)
		if pg.NextCursor == "" {
			return out
		}
		req.Cursor = pg.NextCursor
	}
	l.t.Fatal("paging does not end")
	return nil
}

// summaryTotal is the sum of the months of a summary; it must equal the number of listed entries.
func (l *lib) summaryTotal(f photos.Filter) int {
	l.t.Helper()
	s, err := l.svc.Summary(l.ctx, 0, f)
	if err != nil {
		l.t.Fatal(err)
	}
	n := 0
	for _, m := range s.Months {
		n += m.Count
	}
	if n != s.Total {
		l.t.Fatalf("summary: months add up to %d, total says %d", n, s.Total)
	}
	return n
}

func TestFiltersAndSummaryStayConsistent(t *testing.T) {
	l := newLib(t, "a", "b")
	trip := l.folder("a", nil, "Trip")
	l.albums()

	favs := map[string]bool{}
	var every []entry
	add := func(space string, parent *domain.Node, name string, taken time.Time, mut func(*domain.MediaInfo), fav bool) entry {
		e := l.photoWith(space, parent, name, taken, mut)
		if fav {
			if err := l.stores[space].SetFavorite(l.ctx, e.uuid, time.Now()); err != nil {
				t.Fatal(err)
			}
			favs[e.space+"/"+e.uuid] = true
		}
		every = append(every, e)
		return e
	}
	jan := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	jun := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	add("a", nil, "1.jpg", jan, camera("Canon", "EOS R"), true)
	add("a", &trip, "2.jpg", jan.Add(time.Hour), camera("Canon", "EOS R"), false)
	add("a", &trip, "3.mp4", jun, video, true)
	add("b", nil, "4.jpg", jun.Add(time.Hour), camera("Apple", "iPhone 15"), false)
	add("b", nil, "5.mp4", jun.Add(2*time.Hour), video, false)
	add("b", nil, "6.jpg", jun.Add(3*time.Hour), nil, true)
	l.alb.items["trip"] = []domain.NodeRef{{SpaceID: "a", NodeUUID: every[1].uuid}, {SpaceID: "b", NodeUUID: every[3].uuid}, {SpaceID: "gone", NodeUUID: "x"}}
	l.alb.items["empty"] = nil

	mid := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tripPath := "Trip"
	cases := []struct {
		name string
		req  photos.Request
		want func(e entry, i int) bool
	}{
		{"none", photos.Request{}, func(entry, int) bool { return true }},
		{"favorites", photos.Request{Narrow: photos.Narrow{Favorite: true}}, func(e entry, _ int) bool { return favs[e.space+"/"+e.uuid] }},
		{"videos", photos.Request{Narrow: photos.Narrow{Kind: domain.MediaVideo}}, func(_ entry, i int) bool { return i == 2 || i == 4 }},
		{"images", photos.Request{Narrow: photos.Narrow{Kind: domain.MediaImage}}, func(_ entry, i int) bool { return i != 2 && i != 4 }},
		{"camera", photos.Request{Narrow: photos.Narrow{Camera: "Canon EOS R"}}, func(_ entry, i int) bool { return i == 0 || i == 1 }},
		{"period", photos.Request{Narrow: photos.Narrow{From: &mid, To: &end}}, func(_ entry, i int) bool { return i >= 2 }},
		{"from only", photos.Request{Narrow: photos.Narrow{From: &mid}}, func(_ entry, i int) bool { return i >= 2 }},
		{"to only", photos.Request{Narrow: photos.Narrow{To: &mid}}, func(_ entry, i int) bool { return i < 2 }},
		{"album", photos.Request{Narrow: photos.Narrow{Album: "trip"}}, func(_ entry, i int) bool { return i == 1 || i == 3 }},
		{"empty album", photos.Request{Narrow: photos.Narrow{Album: "empty"}}, func(entry, int) bool { return false }},
		{"space", photos.Request{Space: "b"}, func(e entry, _ int) bool { return e.space == "b" }},
		{"folder", photos.Request{Space: "a", Folder: &tripPath}, func(_ entry, i int) bool { return i == 1 || i == 2 }},
		{"combined", photos.Request{Narrow: photos.Narrow{Favorite: true, Kind: domain.MediaVideo, From: &mid}}, func(_ entry, i int) bool { return i == 2 }},
		{"none match", photos.Request{Narrow: photos.Narrow{Favorite: true, Camera: "Apple iPhone 15"}}, func(entry, int) bool { return false }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var want []entry
			for i, e := range every {
				if c.want(e, i) {
					want = append(want, e)
				}
			}
			wantKeys := entryKeys(order(want))
			// Cursor pagination is unchanged by the filters, whatever the page size.
			for _, limit := range []int{1, 2, 100} {
				req := c.req
				req.Limit = limit
				if got := keys(l.allOf(req)); !equal(got, wantKeys) {
					t.Fatalf("limit %d:\n got %v\nwant %v", limit, got, wantKeys)
				}
			}
			// The scrubber counts exactly what the timeline lists.
			if n := l.summaryTotal(photos.Filter{Space: c.req.Space, Folder: c.req.Folder, Narrow: c.req.Narrow}); n != len(want) {
				t.Fatalf("summary total %d, want %d", n, len(want))
			}
		})
	}

	t.Run("summary months follow the filter", func(t *testing.T) {
		s, err := l.svc.Summary(l.ctx, 0, photos.Filter{Narrow: photos.Narrow{Kind: domain.MediaVideo}})
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Months) != 1 || s.Months[0].Month != 6 || s.Months[0].Count != 2 {
			t.Fatalf("months %+v", s.Months)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		for name, n := range map[string]photos.Narrow{
			"kind":   {Kind: "audio"},
			"period": {From: &end, To: &mid},
		} {
			if _, err := l.svc.List(l.ctx, photos.Request{Narrow: n}); !errors.Is(err, domain.ErrInvalid) {
				t.Errorf("%s: err %v, want ErrInvalid", name, err)
			}
		}
		if _, err := l.svc.List(l.ctx, photos.Request{Narrow: photos.Narrow{Album: "nope"}}); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("unknown album: err %v, want ErrNotFound", err)
		}
	})

	t.Run("cameras", func(t *testing.T) {
		cams, _, err := l.svc.Cameras(l.ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprint(cams)
		if want := fmt.Sprint([]photos.Camera{{Name: "Canon EOS R", Count: 2}, {Name: "Apple iPhone 15", Count: 1}}); got != want {
			t.Fatalf("cameras %s, want %s", got, want)
		}
	})
}

func TestExclusionsInheritByFolder(t *testing.T) {
	l := newLib(t, "a", "b")
	l.albums()
	trip := l.folder("a", nil, "Trip")
	day1 := l.folder("a", &trip, "Day1")
	other := l.folder("a", nil, "Other")
	keep := l.photo("a", &other, "keep.jpg", day.Add(-time.Hour))
	l.photo("a", &trip, "t.jpg", day)
	l.photo("a", &day1, "d.jpg", day.Add(-2*time.Hour))
	rootPic := l.photo("a", nil, "root.jpg", day.Add(-3*time.Hour))
	bPic := l.photo("b", nil, "b.jpg", day.Add(-4*time.Hour))

	count := func() int { return len(l.all(100)) }
	if count() != 5 {
		t.Fatalf("start with %d entries", count())
	}
	total := func() int { return l.summaryTotal(photos.Filter{}) }

	if err := l.svc.SetExcluded(l.ctx, "a", "Trip", true); err != nil {
		t.Fatal(err)
	}
	// The folder and its subfolders are gone from the timeline, the summary (and so the albums by year) and the folder albums.
	if got := keys(l.all(100)); !equal(got, entryKeys(order([]entry{keep, rootPic, bPic}))) {
		t.Fatalf("after excluding Trip: %v", got)
	}
	if total() != 3 {
		t.Fatalf("summary total %d, want 3", total())
	}
	folders, _, err := l.svc.Folders(l.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if f.Path == "Trip" || f.Path == "Trip/Day1" {
			t.Fatalf("excluded folder %q is still an album", f.Path)
		}
	}
	ex, _, err := l.svc.Exclusions(l.ctx)
	if err != nil || len(ex) != 1 || ex[0].SpaceID != "a" || ex[0].Path != "Trip" {
		t.Fatalf("exclusions %+v, %v", ex, err)
	}

	// Excluding twice is harmless; the mark follows the folder when it is renamed or moved (it is keyed by uuid).
	if err := l.svc.SetExcluded(l.ctx, "a", "Trip", true); err != nil {
		t.Fatal(err)
	}
	if err := l.svc.SetExcluded(l.ctx, "a", "Nowhere", true); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown folder: %v", err)
	}

	// Putting it back brings everything back.
	if err := l.svc.SetExcluded(l.ctx, "a", "Trip", false); err != nil {
		t.Fatal(err)
	}
	if count() != 5 || total() != 5 {
		t.Fatalf("after including: %d entries, summary %d", count(), total())
	}

	// Excluding a space (its root) hides the whole space, files at its root included, and nothing else.
	if err := l.svc.SetExcluded(l.ctx, "a", "", true); err != nil {
		t.Fatal(err)
	}
	if got := keys(l.all(100)); !equal(got, entryKeys([]entry{bPic})) {
		t.Fatalf("after excluding space a: %v", got)
	}
	if ex, _, _ := l.svc.Exclusions(l.ctx); len(ex) != 1 || ex[0].Path != "" {
		t.Fatalf("space exclusion %+v", ex)
	}
	if err := l.svc.SetExcluded(l.ctx, "a", "/", false); err != nil {
		t.Fatal(err)
	}
	if count() != 5 {
		t.Fatalf("after including space a: %d", count())
	}
}

func TestDefaultExclusions(t *testing.T) {
	l := newLib(t, "a")
	vis := l.photo("a", nil, "visible.jpg", day)
	for i, name := range []string{".thumbnails", "@eaDir", "THUMBS", "#recycle", ".cache", "__MACOSX"} {
		f := l.folder("a", nil, name)
		l.photo("a", &f, "x.jpg", day.Add(-time.Duration(i+1)*time.Hour))
		sub := l.folder("a", &f, "sub")
		l.photo("a", &sub, "y.jpg", day.Add(-time.Duration(i+10)*time.Hour))
	}
	// A folder that merely contains such a name is not excluded.
	ok := l.folder("a", nil, "Thumbs up")
	okPic := l.photo("a", &ok, "z.jpg", day.Add(-time.Hour*100))
	if got := keys(l.all(100)); !equal(got, entryKeys(order([]entry{vis, okPic}))) {
		t.Fatalf("listed %v", got)
	}
	if n := l.summaryTotal(photos.Filter{}); n != 2 {
		t.Fatalf("summary %d, want 2", n)
	}
}
