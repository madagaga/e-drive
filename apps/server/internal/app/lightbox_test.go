package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/media/mediatest"
)

type photoRow struct {
	SpaceID  string  `json:"space_id"`
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Width    *int    `json:"width"`
	Height   *int    `json:"height"`
	ThumbKey *string `json:"thumb_key"`
	Rotation int     `json:"rotation"`
	Favorite bool    `json:"favorite"`
}

// photoRows lists /api/photos<query> once at least want items are there (the files are processed in the background).
func (m *mediaEnv) photoRows(query string, want int) []photoRow {
	m.t.Helper()
	var items []photoRow
	eventually(m.t, func() bool {
		rec := m.get("/api/photos" + query)
		if rec.Code != 200 {
			m.t.Fatalf("GET /api/photos%s: %d %s", query, rec.Code, rec.Body.String())
		}
		var p struct {
			Items []photoRow `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			m.t.Fatal(err)
		}
		items = p.Items
		return len(items) >= want
	})
	return items
}

func (m *mediaEnv) cacheFile(key, suffix string) string {
	return filepath.Join(m.e.state, "cache", "thumbs", key[:2], key+"-"+suffix+".webp")
}

type rotationAnswer struct {
	Width    *int    `json:"width"`
	Height   *int    `json:"height"`
	Rotation int     `json:"rotation"`
	ThumbKey *string `json:"thumb_key"`
}

func TestLargeDerivative(t *testing.T) {
	fk := &fakeThumbs{}
	m := newMediaEnv(t, fk, 1)
	smallData := mediatest.JPEG(32, 16, 1, nil)
	m.write("small.jpg", smallData)
	m.write("big.jpg", mediatest.JPEG(2400, 1200, 2, nil))
	m.write("clip.mp4", mediatest.MP4(time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC), 7*time.Second, 1280, 720, 0))
	m.scan()
	small := m.waitStatus("small.jpg", "done")
	big := m.waitStatus("big.jpg", "done")
	clip := m.waitStatus("clip.mp4", "done")
	large := func(id string) string { return m.thumbURL(id) + "?size=large" }

	// A native picture that is small enough is its own large derivative.
	rec := m.get(large(small.ID))
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), smallData) || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("small original: %d, %d bytes, %q", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Disposition"))
	}
	if etag := rec.Header().Get("ETag"); etag != `"`+*small.Media.ThumbKey+`-o"` {
		t.Errorf("original ETag = %q", etag)
	}

	// A big one is generated at the first request: 202, then a WebP in the cache.
	if rec := m.get(large(big.ID)); rec.Code != 202 || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("first large request: %d", rec.Code)
	}
	eventually(t, func() bool { return m.get(large(big.ID)).Code == 200 })
	rec = m.get(large(big.ID))
	key := *big.Media.ThumbKey
	if rec.Header().Get("Content-Type") != "image/webp" || rec.Header().Get("ETag") != `"`+key+`-l"` {
		t.Errorf("large headers: %q %q", rec.Header().Get("Content-Type"), rec.Header().Get("ETag"))
	}
	if _, err := os.Stat(m.cacheFile(key, "l")); err != nil {
		t.Errorf("large cache file: %v", err)
	}
	if _, err := os.Stat(m.cacheFile(key, "g")); err != nil {
		t.Errorf("grid cache file must stay next to it: %v", err)
	}
	larges := 0
	for _, r := range fk.requests() {
		if r.Large {
			larges++
			if r.Rotation != 0 || r.Width != 2400 || r.Height != 1200 {
				t.Errorf("large request = %+v", r)
			}
		}
	}
	if larges != 1 {
		t.Errorf("large derivative generated %d times, want once (then cached)", larges)
	}

	// Videos have no large version; unknown sizes are refused.
	if rec := m.get(large(clip.ID)); rec.Code != 404 || !strings.Contains(rec.Body.String(), "unsupported") {
		t.Errorf("video large: %d %s", rec.Code, rec.Body.String())
	}
	if rec := m.get(m.thumbURL(big.ID) + "?size=huge"); rec.Code != 400 {
		t.Errorf("bad size: %d", rec.Code)
	}
}

func TestLargeFallsBackToTheOriginalWithoutTools(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{noTools: true}, 1)
	data := mediatest.JPEG(2400, 1200, 2, nil)
	m.write("big.jpg", data)
	m.scan()
	big := m.waitStatus("big.jpg", "unsupported")
	rec := m.get(m.thumbURL(big.ID) + "?size=large")
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), data) {
		t.Fatalf("fallback: %d, %d bytes", rec.Code, rec.Body.Len())
	}
}

func TestLargeFailureIsRemembered(t *testing.T) {
	fk := &fakeThumbs{}
	m := newMediaEnv(t, fk, 1)
	m.write("big.jpg", mediatest.JPEG(2400, 1200, 2, nil))
	m.scan()
	big := m.waitStatus("big.jpg", "done")
	fk.failLarge(true)
	url := m.thumbURL(big.ID) + "?size=large"
	if rec := m.get(url); rec.Code != 202 {
		t.Fatalf("first: %d", rec.Code)
	}
	eventually(t, func() bool { return m.get(url).Code == 404 })
	n := len(fk.requests())
	for i := 0; i < 3; i++ {
		m.get(url)
	}
	time.Sleep(50 * time.Millisecond)
	if got := len(fk.requests()); got != n {
		t.Errorf("a failed derivative was retried: %d requests, want %d", got, n)
	}
}

func TestRotation(t *testing.T) {
	fk := &fakeThumbs{}
	m := newMediaEnv(t, fk, 1)
	smallData := mediatest.JPEG(32, 16, 1, nil)
	m.write("small.jpg", smallData)
	m.scan()
	small := m.waitStatus("small.jpg", "done")
	key := *small.Media.ThumbKey
	rotURL := "/api/spaces/" + m.space.ID + "/nodes/" + small.ID + "/rotation"
	put := func(body string) (int, rotationAnswer) {
		rec := m.send("PUT", rotURL, body)
		var a rotationAnswer
		_ = json.Unmarshal(rec.Body.Bytes(), &a)
		return rec.Code, a
	}

	code, a := put(`{"degrees":90}`)
	if code != 200 || a.Rotation != 90 || *a.Width != 16 || *a.Height != 32 {
		t.Fatalf("rotate 90: %d %+v", code, a)
	}
	// 32x16 displayed 32x16 becomes 16x32; the key (and so the URL and the cache entry) carries the rotation.
	if a.ThumbKey == nil || *a.ThumbKey != key+"-r90" {
		t.Fatalf("thumb key = %v, want %s-r90", a.ThumbKey, key)
	}
	if _, err := os.Stat(m.cacheFile(key, "g90")); err != nil {
		t.Errorf("rotated grid thumbnail must be generated: %v", err)
	}
	if _, err := os.Stat(m.cacheFile(key, "g")); err != nil {
		t.Errorf("the unrotated thumbnail is a separate cache entry: %v", err)
	}
	var sawRotated bool
	for _, r := range fk.requests() {
		if r.Rotation == 90 && !r.Large {
			sawRotated = true
			if r.Width != 16 || r.Height != 32 {
				t.Errorf("rotated request must carry the displayed size: %+v", r)
			}
		}
	}
	if !sawRotated {
		t.Error("the thumbnailer never got the rotation")
	}
	rec := m.get(m.thumbURL(small.ID) + "?v=" + *a.ThumbKey)
	if rec.Code != 200 || rec.Header().Get("ETag") != `"`+key+`-r90-g"` || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("rotated thumb: %d %q %q", rec.Code, rec.Header().Get("ETag"), rec.Header().Get("Cache-Control"))
	}
	// The listings report the rotated size and key.
	row := m.photoRows("", 1)[0]
	if row.Rotation != 90 || *row.Width != 16 || *row.Height != 32 || *row.ThumbKey != key+"-r90" {
		t.Errorf("photo row = %+v", row)
	}
	if n := m.list()["small.jpg"]; *n.Media.Width != 16 || *n.Media.ThumbKey != key+"-r90" {
		t.Errorf("node listing = %+v", n.Media)
	}
	// A rotated picture is no longer its own large derivative.
	url := m.thumbURL(small.ID) + "?size=large"
	if rec := m.get(url); rec.Code != 202 {
		t.Fatalf("rotated large: %d, want 202", rec.Code)
	}
	eventually(t, func() bool { return m.get(url).Code == 200 })
	if rec := m.get(url); rec.Header().Get("Content-Type") != "image/webp" {
		t.Errorf("rotated large type = %q", rec.Header().Get("Content-Type"))
	}
	if _, err := os.Stat(m.cacheFile(key, "l90")); err != nil {
		t.Errorf("rotated large cache file: %v", err)
	}

	// Back to 0: the original key, the original as the large derivative, the file never written.
	code, a = put(`{"degrees":0}`)
	if code != 200 || a.Rotation != 0 || *a.ThumbKey != key || *a.Width != 32 {
		t.Fatalf("rotate 0: %d %+v", code, a)
	}
	if rec := m.get(url); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), smallData) {
		t.Errorf("after reset the original must be served: %d", rec.Code)
	}
	if got, _ := os.ReadFile(filepath.Join(m.root, "small.jpg")); !bytes.Equal(got, smallData) {
		t.Error("the original file was modified")
	}

	for _, bad := range []string{`{"degrees":45}`, `{"degrees":-90}`, `{}`, `{"degrees":"90"}`, ``} {
		if code, _ := put(bad); code != 400 {
			t.Errorf("body %q: %d, want 400", bad, code)
		}
	}
	if rec := m.send("PUT", "/api/spaces/"+m.space.ID+"/nodes/nope/rotation", `{"degrees":90}`); rec.Code != 404 {
		t.Errorf("unknown node: %d", rec.Code)
	}
}

func TestRotationSurvivesAFileChange(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	m.write("a.jpg", mediatest.JPEG(32, 16, 1, nil))
	m.scan()
	a := m.waitStatus("a.jpg", "done")
	if rec := m.send("PUT", "/api/spaces/"+m.space.ID+"/nodes/"+a.ID+"/rotation", `{"degrees":270}`); rec.Code != 200 {
		t.Fatalf("rotate: %d", rec.Code)
	}
	m.write("a.jpg", mediatest.JPEG(48, 16, 5, nil))
	bump(t, m.root, "a.jpg")
	m.scan()
	eventually(t, func() bool {
		n := m.list()["a.jpg"]
		return n.Media != nil && n.Media.ThumbStatus == "done" && n.Media.Width != nil && *n.Media.Height == 48
	})
	if n := m.list()["a.jpg"]; *n.Media.Width != 16 {
		t.Errorf("size = %dx%d, want the new picture turned 270 degrees: 16x48", *n.Media.Width, *n.Media.Height)
	}
}

func TestMediaInfoEndpoint(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	taken := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	m.write("Trips/2022/a.jpg", mediatest.JPEG(32, 16, 1, &mediatest.EXIF{Make: "Canon", Model: "EOS R", Taken: taken}))
	m.write("b.jpg", mediatest.JPEG(16, 16, 2, nil))
	m.scan()
	rows := m.photoRows("", 2)
	var a photoRow
	for _, r := range rows {
		if r.Name == "a.jpg" {
			a = r
		}
	}
	info := func(id string) (int, map[string]any) {
		rec := m.get("/api/spaces/" + m.space.ID + "/nodes/" + id + "/info")
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := info(a.ID)
	if code != 200 {
		t.Fatalf("info: %d", code)
	}
	for k, want := range map[string]any{
		"id": a.ID, "space_id": m.space.ID, "space_name": "photos", "name": "a.jpg", "path": "/Trips/2022/a.jpg",
		"folder_path": "/Trips/2022", "camera_make": "Canon", "camera_model": "EOS R", "kind": "image", "mime": "image/jpeg",
		"taken_at": taken.Format(time.RFC3339), "taken_source": "exif", "favorite": false, "rotation": float64(0),
		"width": float64(32), "height": float64(16),
	} {
		if out[k] != want {
			t.Errorf("info[%q] = %v, want %v", k, out[k], want)
		}
	}
	if sz, _ := out["size"].(float64); sz <= 0 {
		t.Errorf("size = %v", out["size"])
	}
	// The camera is not in the list payloads.
	if rec := m.get("/api/photos"); strings.Contains(rec.Body.String(), "camera") {
		t.Error("camera fields must only be in the info endpoint")
	}
	// A file at the root has "/" as its folder; favourite and albums are reported.
	var b photoRow
	for _, r := range rows {
		if r.Name == "b.jpg" {
			b = r
		}
	}
	if rec := m.send("PUT", "/api/spaces/"+m.space.ID+"/favorites/"+b.ID, ""); rec.Code != 204 {
		t.Fatalf("favorite: %d", rec.Code)
	}
	if rec := m.send("POST", "/api/albums", `{"name":"Best","items":[{"space_id":"`+m.space.ID+`","id":"`+b.ID+`"}]}`); rec.Code != 201 {
		t.Fatalf("album: %d %s", rec.Code, rec.Body.String())
	}
	_, out = info(b.ID)
	albums, _ := out["albums"].([]any)
	if out["folder_path"] != "/" || out["favorite"] != true || out["camera_make"] != nil || len(albums) != 1 {
		t.Errorf("root file info = %v", out)
	}
	if code, _ := info("nope"); code != 404 {
		t.Errorf("unknown node: %d", code)
	}
	m.write("notes.txt", []byte("x"))
	m.scan()
	if code, _ := info(m.list()["notes.txt"].ID); code != 404 {
		t.Errorf("text file info: %d", code)
	}
}

func TestFolderAlbumsEndpoint(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	t1 := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	t2 := time.Date(2023, 8, 9, 10, 11, 12, 0, time.UTC)
	m.write("Trips/a.jpg", mediatest.JPEG(32, 16, 1, &mediatest.EXIF{Taken: t1}))
	m.write("Trips/b.jpg", mediatest.JPEG(32, 16, 2, &mediatest.EXIF{Taken: t2}))
	m.write("c.jpg", mediatest.JPEG(16, 16, 3, &mediatest.EXIF{Taken: t2.Add(time.Hour)}))
	m.write(".cache/d.jpg", mediatest.JPEG(16, 16, 4, &mediatest.EXIF{Taken: t2}))
	m.write("Docs/x.txt", []byte("x"))
	m.scan()
	m.photoRows("", 3)

	rec := m.get("/api/albums/folders")
	var res struct {
		Items []struct {
			SpaceID string `json:"space_id"`
			Path    string `json:"path"`
			Name    string `json:"name"`
			Count   int    `json:"count"`
			FirstAt string `json:"first_at"`
			LastAt  string `json:"last_at"`
			Cover   struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"cover"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != 200 {
		t.Fatalf("folders: %d %s", rec.Code, rec.Body.String())
	}
	if len(res.Items) != 2 {
		t.Fatalf("folder albums = %+v (hidden and media-less folders are excluded)", res.Items)
	}
	root, trips := res.Items[0], res.Items[1] // the root holds the newest picture
	if root.Path != "/" || root.Name != "photos" || root.Count != 1 || root.Cover.Name != "c.jpg" {
		t.Errorf("root album = %+v", root)
	}
	if trips.Path != "/Trips" || trips.Name != "Trips" || trips.Count != 2 || trips.Cover.Name != "b.jpg" ||
		trips.FirstAt != t1.Format(time.RFC3339) || trips.LastAt != t2.Format(time.RFC3339) {
		t.Errorf("Trips album = %+v", trips)
	}

	// The timeline filtered by folder.
	rows := m.photoRows("?space="+m.space.ID+"&folder=%2FTrips", 2)
	if len(rows) != 2 || rows[0].Name != "b.jpg" || rows[1].Name != "a.jpg" {
		t.Errorf("folder timeline = %+v", rows)
	}
	if rows := m.photoRows("?space="+m.space.ID+"&folder=", 1); len(rows) != 1 || rows[0].Name != "c.jpg" {
		t.Errorf("root timeline = %+v", rows)
	}
	if rec := m.get("/api/photos?space=" + m.space.ID + "&folder=%2FNope"); rec.Code != 404 {
		t.Errorf("missing folder: %d", rec.Code)
	}
	if rec := m.get("/api/photos?folder=%2FTrips"); rec.Code != 400 {
		t.Errorf("folder without space: %d", rec.Code)
	}
	if rec := m.get("/api/photos?space=nope"); rec.Code != 404 {
		t.Errorf("unknown space: %d", rec.Code)
	}
	rec = m.get("/api/photos/summary?space=" + m.space.ID + "&folder=%2FTrips")
	var s struct {
		Total             int `json:"total"`
		Indexing          int `json:"indexing"`
		ThumbnailsPending int `json:"thumbnails_pending"`
		Pending           int `json:"pending"`
		Months            []struct{ Year, Month, Count int }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != 200 || s.Total != 2 || len(s.Months) != 2 {
		t.Errorf("folder summary: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSummaryDistinguishesIndexingFromThumbnails(t *testing.T) {
	gate := make(chan struct{})
	m := newMediaEnv(t, &fakeThumbs{gate: gate}, 1)
	m.write("a.jpg", mediatest.JPEG(16, 16, 1, nil))
	m.scan()
	// The worker holds the file: its metadata is not stored yet, so it is "indexing".
	eventually(t, func() bool {
		var s struct {
			Indexing, ThumbnailsPending, Pending int
		}
		rec := m.get("/api/photos/summary")
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		if s.Pending != s.Indexing+s.ThumbnailsPending {
			t.Fatalf("pending = %d, want the sum of %d and %d", s.Pending, s.Indexing, s.ThumbnailsPending)
		}
		return s.Indexing == 1 && s.ThumbnailsPending == 0
	})
	close(gate)
	m.waitStatus("a.jpg", "done")
	rec := m.get("/api/photos/summary")
	if !strings.Contains(rec.Body.String(), `"indexing":0`) || !strings.Contains(rec.Body.String(), `"thumbnails_pending":0`) {
		t.Errorf("summary after processing: %s", rec.Body.String())
	}
}
