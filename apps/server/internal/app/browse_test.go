package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/browse"
	"e-drive/internal/domain"
	"e-drive/internal/search"
)

var browseBase = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// browseEnv returns a scanned space "docs" whose files have known modification times (hours after browseBase):
// the hidden ones (dot folder, masked folder, trashed file) must never show up.
func browseEnv(t *testing.T) (*Core, domain.Space, string) {
	t.Helper()
	e := newEnv(t)
	core := e.openWith(t)
	t.Cleanup(func() { core.Close() })
	root := filepath.Join(e.data, "docs")
	files := map[string]int{
		"photos/p1.jpg": 10, "photos/p2.PNG": 9, "photos/v1.mp4": 8,
		"docs/a.pdf": 7, "docs/b.docx": 6,
		"music/s.mp3":   5,
		"stuff/x.zip":   4,
		"stuff/y.bin":   3,
		"stuff/noext":   2,
		".hidden/h.jpg": 11, "secret/s.jpg": 12, "trashme.jpg": 13,
		"To sort/in1.jpg": 14, "To sort/in2.pdf": 1,
	}
	for rel, h := range files {
		writeFile(t, root, rel, "0123456789") // 10 bytes each
		mt := browseBase.Add(time.Duration(h) * time.Hour)
		if err := os.Chtimes(osPath(root, rel), mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	s, err := core.Spaces.Create(context.Background(), "docs", root)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	ctx := context.Background()
	if err := core.Spaces.SetMasked(ctx, s.ID, mustNode(t, core, s.ID, "secret").UUID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.Trash(ctx, s.ID, "/trashme.jpg"); err != nil {
		t.Fatal(err)
	}
	return core, s, root
}

func itemNames(items []browse.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Path)
	}
	return out
}

func equalList(a, b []string) bool {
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

func TestBrowseKindStats(t *testing.T) {
	ctx := context.Background()
	core, s, root := browseEnv(t)
	clock := time.Now()
	core.Browse.(*browse.FanOut).Now = func() time.Time { return clock }

	check := func(want map[string][2]int64) {
		t.Helper()
		st, err := core.Browse.Stats(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(st.Kinds) != len(domain.FileClasses) {
			t.Fatalf("kinds = %+v", st.Kinds)
		}
		for i, k := range st.Kinds {
			if k.Kind != domain.FileClasses[i] {
				t.Fatalf("kind %d is %q, want %q", i, k.Kind, domain.FileClasses[i])
			}
			if w := want[k.Kind]; k.Count != w[0] || k.Bytes != w[1] {
				t.Fatalf("%s = %d files / %d bytes; want %v", k.Kind, k.Count, k.Bytes, w)
			}
		}
	}
	want := map[string][2]int64{"images": {3, 30}, "videos": {1, 10}, "documents": {3, 30}, "audio": {1, 10}, "archives": {1, 10}, "other": {2, 20}}
	check(want)

	// One space, and an unknown space.
	one, err := core.Browse.Stats(ctx, s.ID)
	if err != nil || one.Kinds[0].Count != 3 {
		t.Fatalf("Stats(space) = %+v, %v", one, err)
	}
	if _, err := core.Browse.Stats(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Stats(unknown) = %v", err)
	}

	// A new file is counted once the cached statistics expire.
	writeFile(t, root, "music/t.flac", "0123456789")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	check(want)
	clock = clock.Add(browse.StatsTTL + time.Second)
	want["audio"] = [2]int64{2, 20}
	check(want)
}

// The classes of the statistics, of the browse listing and of the search filter come from the same extension tables.
func TestBrowseKindsMatchSearchFilter(t *testing.T) {
	ctx := context.Background()
	core, s, _ := browseEnv(t)
	for _, tc := range []struct{ kind, query, want string }{
		{"audio", "s", "music/s.mp3"},
		{"archives", "x", "stuff/x.zip"},
		{"other", "noext", "stuff/noext"},
		{"other", "y", "stuff/y.bin"},
		{"images", "p2", "photos/p2.PNG"},
	} {
		res, err := core.Search.Search(ctx, search.Request{Query: tc.query, Kind: tc.kind, SpaceID: s.ID, NoContent: true})
		if err != nil {
			t.Fatalf("Search(kind=%s): %v", tc.kind, err)
		}
		var got []string
		for _, h := range res.Hits {
			got = append(got, h.Path)
		}
		if len(got) != 1 || got[0] != tc.want {
			t.Fatalf("Search(%q, kind=%s) = %v; want [%s]", tc.query, tc.kind, got, tc.want)
		}
		page, err := core.Browse.List(ctx, browse.Request{Kind: tc.kind})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, it := range page.Items {
			if it.Path == tc.want {
				found = true
			}
			if domain.FileKindOf(it.Node.Name) != tc.kind {
				t.Fatalf("browse kind=%s returned %s", tc.kind, it.Path)
			}
		}
		if !found {
			t.Fatalf("browse kind=%s misses %s: %v", tc.kind, tc.want, itemNames(page.Items))
		}
	}
}

func TestBrowseList(t *testing.T) {
	ctx := context.Background()
	core, s, _ := browseEnv(t)

	// Images newest first, paged two by two; the hidden, masked and trashed files are absent.
	p1, err := core.Browse.List(ctx, browse.Request{Kind: "images", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(p1.Items); !equalList(got, []string{"To sort/in1.jpg", "photos/p1.jpg"}) || p1.NextCursor == "" {
		t.Fatalf("page 1 = %v (cursor %q)", got, p1.NextCursor)
	}
	p2, err := core.Browse.List(ctx, browse.Request{Kind: "images", Limit: 2, Cursor: p1.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if got := itemNames(p2.Items); !equalList(got, []string{"photos/p2.PNG"}) || p2.NextCursor != "" {
		t.Fatalf("page 2 = %v (cursor %q)", got, p2.NextCursor)
	}
	if p1.Items[0].SpaceID != s.ID || p1.Items[0].Node.Size != 10 || p1.Items[0].Node.Mtime.IsZero() {
		t.Fatalf("item = %+v", p1.Items[0])
	}

	// Every file of every kind, newest first.
	all, err := core.Browse.List(ctx, browse.Request{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"To sort/in1.jpg", "photos/p1.jpg", "photos/p2.PNG", "photos/v1.mp4", "docs/a.pdf", "docs/b.docx", "music/s.mp3", "stuff/x.zip", "stuff/y.bin", "stuff/noext", "To sort/in2.pdf"}
	if got := itemNames(all.Items); !equalList(got, want) {
		t.Fatalf("all = %v", got)
	}
	// "media" is the pictures and the videos.
	m, err := core.Browse.List(ctx, browse.Request{Kind: "media"})
	if err != nil || len(m.Items) != 4 {
		t.Fatalf("media = %v, %v", itemNames(m.Items), err)
	}

	// The favourite flag.
	if err := core.Spaces.SetFavorite(ctx, s.ID, mustNode(t, core, s.ID, "photos/p2.PNG").UUID); err != nil {
		t.Fatal(err)
	}
	fav, _ := core.Browse.List(ctx, browse.Request{Kind: "images", Space: s.ID})
	for _, it := range fav.Items {
		if it.Favorite != (it.Path == "photos/p2.PNG") {
			t.Fatalf("favourite of %s = %v", it.Path, it.Favorite)
		}
	}

	for _, bad := range []browse.Request{{Kind: "folders"}, {Kind: "nope"}, {Cursor: "garbage"}} {
		if _, err := core.Browse.List(ctx, bad); !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("List(%+v) = %v; want ErrInvalid", bad, err)
		}
	}
	if _, err := core.Browse.List(ctx, browse.Request{Space: "nope"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown space: %v", err)
	}
}

func TestBrowseInbox(t *testing.T) {
	ctx := context.Background()
	core, s, _ := browseEnv(t)

	// Feature off: nothing.
	if page, err := core.Browse.List(ctx, browse.Request{Inbox: true}); err != nil || len(page.Items) != 0 {
		t.Fatalf("inbox off = %v, %v", itemNames(page.Items), err)
	}
	enableReceiving(t, core, s.ID, toSort, false)
	page, err := core.Browse.List(ctx, browse.Request{Inbox: true})
	if err != nil || !equalList(itemNames(page.Items), []string{"To sort/in1.jpg", "To sort/in2.pdf"}) {
		t.Fatalf("inbox = %v, %v", itemNames(page.Items), err)
	}
	page, err = core.Browse.List(ctx, browse.Request{Inbox: true, Kind: "images"})
	if err != nil || !equalList(itemNames(page.Items), []string{"To sort/in1.jpg"}) {
		t.Fatalf("inbox images = %v, %v", itemNames(page.Items), err)
	}
	// A file the user dismissed is not waiting any more.
	if err := core.Spaces.DismissInbox(ctx, s.ID, mustNode(t, core, s.ID, "To sort/in1.jpg").UUID); err != nil {
		t.Fatal(err)
	}
	page, _ = core.Browse.List(ctx, browse.Request{Inbox: true})
	if !equalList(itemNames(page.Items), []string{"To sort/in2.pdf"}) {
		t.Fatalf("inbox after dismiss = %v", itemNames(page.Items))
	}
	// Another space than the inbox one has nothing.
	if page, err = core.Browse.List(ctx, browse.Request{Inbox: true, Space: "other"}); err != nil || len(page.Items) != 0 {
		t.Fatalf("inbox of another space = %v, %v", itemNames(page.Items), err)
	}
}

func TestBrowseRecent(t *testing.T) {
	ctx := context.Background()
	core, s, _ := browseEnv(t)
	res, err := core.Browse.Recent(ctx, "", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, g := range res.Groups {
		paths = append(paths, g.FolderPath)
	}
	if want := []string{"/To sort", "/photos", "/docs", "/music", "/stuff"}; !equalList(paths, want) {
		t.Fatalf("groups = %v; want %v", paths, want)
	}
	g := res.Groups[1]
	if g.FolderName != "photos" || g.SpaceID != s.ID || g.Count != 3 || g.Kinds["images"] != 2 || g.Kinds["videos"] != 1 ||
		len(g.Items) != 1 || g.Items[0].Path != "photos/p1.jpg" || !g.UpdatedAt.Equal(browseBase.Add(10*time.Hour)) {
		t.Fatalf("photos group = %+v", g)
	}
	res, err = core.Browse.Recent(ctx, s.ID, 2, 3)
	if err != nil || len(res.Groups) != 2 || len(res.Groups[1].Items) != 3 {
		t.Fatalf("limit 2 = %+v, %v", res, err)
	}
	if got := itemNames(res.Groups[1].Items); !equalList(got, []string{"photos/p1.jpg", "photos/p2.PNG", "photos/v1.mp4"}) {
		t.Fatalf("items = %v", got)
	}
	if _, err := core.Browse.Recent(ctx, "nope", 0, 0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown space: %v", err)
	}
}

func TestBrowseOverHTTP(t *testing.T) {
	core, s, _ := browseEnv(t)
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	defer srv.Close()
	get := func(url string) (int, string) {
		t.Helper()
		resp, err := nethttp.Get(srv.URL + url)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	code, body := get("/api/stats/kinds?space=" + s.ID)
	var stats struct {
		Kinds []struct {
			Kind  string `json:"kind"`
			Count int64  `json:"count"`
			Bytes int64  `json:"bytes"`
		} `json:"kinds"`
		Skipped []any `json:"skipped_spaces"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &stats) != nil || len(stats.Kinds) != 6 || stats.Kinds[0].Kind != "images" ||
		stats.Kinds[0].Count != 3 || stats.Kinds[0].Bytes != 30 || stats.Skipped == nil {
		t.Fatalf("stats: %d %s", code, body)
	}

	code, body = get("/api/recent?limit=1&per_folder=2")
	var recent struct {
		Groups []struct {
			SpaceID     string         `json:"space_id"`
			FolderPath  string         `json:"folder_path"`
			FolderName  string         `json:"folder_name"`
			KindSummary map[string]int `json:"kind_summary"`
			Count       int            `json:"count"`
			UpdatedAt   string         `json:"updated_at"`
			Items       []struct {
				ParentPath string `json:"parent_path"`
				FileKind   string `json:"file_kind"`
				Node       struct {
					Name     string `json:"name"`
					Size     int64  `json:"size"`
					Mtime    string `json:"mtime"`
					Favorite bool   `json:"favorite"`
				} `json:"node"`
			} `json:"items"`
		} `json:"groups"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &recent) != nil || len(recent.Groups) != 1 {
		t.Fatalf("recent: %d %s", code, body)
	}
	g := recent.Groups[0]
	if g.FolderPath != "/To sort" || g.SpaceID != s.ID || g.Count != 2 || g.KindSummary["images"] != 1 || g.KindSummary["documents"] != 1 ||
		len(g.Items) != 2 || g.Items[0].Node.Name != "in1.jpg" || g.Items[0].FileKind != "images" || g.Items[0].ParentPath != "/To sort" || g.Items[0].Node.Size != 10 {
		t.Fatalf("recent group: %s", body)
	}

	code, body = get("/api/browse?kind=images&limit=2&space=" + s.ID)
	var page struct {
		Items      []struct{ Node struct{ Name string } } `json:"items"`
		NextCursor *string                                `json:"next_cursor"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &page) != nil || len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatalf("browse: %d %s", code, body)
	}
	code, body = get("/api/browse?kind=images&limit=2&cursor=" + *page.NextCursor)
	if code != 200 || !strings.Contains(body, `"p2.PNG"`) || !strings.Contains(body, `"next_cursor":null`) {
		t.Fatalf("browse page 2: %d %s", code, body)
	}
	code, body = get("/api/browse?source=inbox")
	if code != 200 || !strings.Contains(body, `"items":[]`) {
		t.Fatalf("browse inbox off: %d %s", code, body)
	}

	for url, want := range map[string]int{
		"/api/browse?kind=folders":     400,
		"/api/browse?limit=0":          400,
		"/api/browse?cursor=bad":       400,
		"/api/browse?source=elsewhere": 400,
		"/api/browse?space=nope":       404,
		"/api/recent?limit=x":          400,
		"/api/recent?per_folder=-1":    400,
		"/api/stats/kinds?space=nope":  404,
	} {
		if code, body := get(url); code != want || !strings.Contains(body, `"error"`) {
			t.Fatalf("GET %s = %d %s; want %d", url, code, body, want)
		}
	}
}
