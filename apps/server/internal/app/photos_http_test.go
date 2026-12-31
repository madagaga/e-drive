package app

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"e-drive/internal/media/mediatest"
)

func TestPhotosEndpoints(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	t1 := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	t2 := time.Date(2023, 8, 9, 10, 11, 12, 0, time.UTC)
	m.write("Trips/a.jpg", mediatest.JPEG(32, 16, 1, &mediatest.EXIF{Taken: t1}))
	m.write("b.jpg", mediatest.JPEG(16, 16, 2, &mediatest.EXIF{Taken: t2}))
	m.write(".cache/c.jpg", mediatest.JPEG(16, 16, 3, &mediatest.EXIF{Taken: t2}))
	m.write("notes.txt", []byte("x"))
	m.scan()
	m.waitStatus("b.jpg", "done")

	type page struct {
		Items []struct {
			SpaceID  string  `json:"space_id"`
			ID       string  `json:"id"`
			Path     string  `json:"path"`
			Kind     string  `json:"kind"`
			TakenAt  string  `json:"taken_at"`
			ThumbKey *string `json:"thumb_key"`
		} `json:"items"`
		NextCursor    *string `json:"next_cursor"`
		SkippedSpaces []any   `json:"skipped_spaces"`
	}
	get := func(q string) page {
		t.Helper()
		var p page
		eventually(t, func() bool { // the second file may still be processed
			rec := m.get("/api/photos" + q)
			if rec.Code != 200 {
				t.Fatalf("GET /api/photos%s: %d %s", q, rec.Code, rec.Body.String())
			}
			p = page{}
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			return len(p.Items) == 2 || q != ""
		})
		return p
	}
	p := get("")
	if len(p.Items) != 2 || p.Items[0].Path != "/b.jpg" || p.Items[1].Path != "/Trips/a.jpg" || p.NextCursor != nil {
		t.Fatalf("page = %+v", p)
	}
	if p.Items[0].SpaceID != m.space.ID || p.Items[0].TakenAt != t2.Format(time.RFC3339) || p.Items[0].Kind != "image" {
		t.Errorf("first item = %+v", p.Items[0])
	}

	one := get("?limit=1")
	if len(one.Items) != 1 || one.NextCursor == nil {
		t.Fatalf("limit 1: %+v", one)
	}
	rest := get("?limit=1&cursor=" + url.QueryEscape(*one.NextCursor))
	if len(rest.Items) != 1 || rest.Items[0].Path != "/Trips/a.jpg" || rest.NextCursor != nil {
		t.Fatalf("second page: %+v", rest)
	}
	jump := get("?before=" + url.QueryEscape(t2.Format(time.RFC3339)))
	if len(jump.Items) != 1 || jump.Items[0].Path != "/Trips/a.jpg" {
		t.Fatalf("before: %+v", jump)
	}

	for _, bad := range []string{"?limit=0", "?before=yesterday", "?cursor=zzz"} {
		if rec := m.get("/api/photos" + bad); rec.Code != 400 {
			t.Errorf("%s: status %d, want 400", bad, rec.Code)
		}
	}

	rec := m.get("/api/photos/summary")
	var s struct {
		Months  []struct{ Year, Month, Count int } `json:"months"`
		Total   int                                `json:"total"`
		Pending int                                `json:"pending"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != 200 {
		t.Fatalf("summary: %d %s", rec.Code, rec.Body.String())
	}
	if s.Total != 2 || len(s.Months) != 2 || s.Months[0].Year != 2023 || s.Months[0].Month != 8 || s.Months[1].Year != 2022 {
		t.Errorf("summary = %+v", s)
	}
}

func TestPhotosTextSearch(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	exif := &mediatest.EXIF{Taken: time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC), Make: "Canon", Model: "EOS R"}
	m.write("IMG20260715.jpg", mediatest.JPEG(32, 16, 1, exif))
	m.write("beach.jpg", mediatest.JPEG(16, 16, 2, nil))
	m.scan()
	m.waitStatus("IMG20260715.jpg", "done")
	m.waitStatus("beach.jpg", "done")
	for q, want := range map[string]int{"0715": 1, "each": 1, "be": 1, "ea": 0, "0715 eos": 1, "each eos": 0} {
		var s struct {
			Total int `json:"total"`
		}
		rec := m.get("/api/photos/summary?q=" + url.QueryEscape(q))
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != 200 || s.Total != want {
			t.Errorf("q=%q: %d %s; want %d", q, rec.Code, rec.Body.String(), want)
		}
	}
}

func TestPhotosFiltersAndExclusionsEndpoints(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	t1 := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	t2 := time.Date(2023, 8, 9, 10, 11, 12, 0, time.UTC)
	m.write("Trips/a.jpg", mediatest.JPEG(32, 16, 1, &mediatest.EXIF{Taken: t1, Make: "Canon", Model: "EOS R"}))
	m.write("Trips/Day1/d.jpg", mediatest.JPEG(32, 16, 4, &mediatest.EXIF{Taken: t1.Add(time.Hour)}))
	m.write("b.jpg", mediatest.JPEG(16, 16, 2, &mediatest.EXIF{Taken: t2}))
	m.write("@eaDir/c.jpg", mediatest.JPEG(16, 16, 3, &mediatest.EXIF{Taken: t2}))
	m.scan()
	m.waitStatus("b.jpg", "done")

	paths := func(q string) []string {
		t.Helper()
		var out []string
		eventually(t, func() bool {
			rec := m.get("/api/photos" + q)
			if rec.Code != 200 {
				t.Fatalf("GET /api/photos%s: %d %s", q, rec.Code, rec.Body.String())
			}
			var p struct {
				Items []struct {
					Path string `json:"path"`
				} `json:"items"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			out = nil
			for _, it := range p.Items {
				out = append(out, it.Path)
			}
			return len(out) >= 3 || q != ""
		})
		return out
	}
	total := func(q string) int {
		t.Helper()
		var s struct {
			Total int `json:"total"`
		}
		rec := m.get("/api/photos/summary" + q)
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != 200 {
			t.Fatalf("summary%s: %d %s", q, rec.Code, rec.Body.String())
		}
		return s.Total
	}
	// The cache folder @eaDir is left out by default.
	if got := paths(""); len(got) != 3 {
		t.Fatalf("timeline %v", got)
	}
	cases := []struct {
		q    string
		want int
	}{
		{"?kind=video", 0},
		{"?kind=image", 3},
		{"?camera=" + url.QueryEscape("Canon EOS R"), 1},
		{"?from=" + url.QueryEscape(t2.Format(time.RFC3339)), 1},
		{"?to=" + url.QueryEscape(t2.Format(time.RFC3339)), 2},
		{"?favorite=1", 0},
		// Free text: words of the name (prefix) and of the camera, all of them.
		{"?q=jpg", 3},
		{"?q=" + url.QueryEscape("canon"), 1},
		{"?q=" + url.QueryEscape("jpg eos"), 1},
		{"?q=" + url.QueryEscape("a"), 1},
		{"?q=" + url.QueryEscape("canon b"), 0},
		{"?q=zzz", 0},
		{"?q=" + url.QueryEscape("._-"), 3}, // no word: no filter
	}
	for _, c := range cases {
		if got := paths(c.q); len(got) != c.want {
			t.Errorf("%s: %v, want %d entries", c.q, got, c.want)
		}
		if n := total(c.q); n != c.want {
			t.Errorf("summary%s: %d, want %d", c.q, n, c.want)
		}
	}
	for _, bad := range []string{"?kind=audio", "?from=yesterday", "?album=nope&kind=image", "?from=" + url.QueryEscape(t2.Format(time.RFC3339)) + "&to=" + url.QueryEscape(t1.Format(time.RFC3339))} {
		if rec := m.get("/api/photos" + bad); rec.Code != 400 && rec.Code != 404 {
			t.Errorf("%s: status %d, want 400 or 404", bad, rec.Code)
		}
	}

	rec := m.get("/api/photos/cameras")
	var cams struct {
		Items []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cams); err != nil || rec.Code != 200 || len(cams.Items) != 1 || cams.Items[0].Name != "Canon EOS R" {
		t.Fatalf("cameras: %d %s", rec.Code, rec.Body.String())
	}

	// Exclude a folder: it and its subfolder leave the timeline; Drive still lists the files.
	ex := "/api/photos/exclusions?space=" + m.space.ID
	if rec := m.send("PUT", ex+"&path="+url.QueryEscape("/Trips"), ""); rec.Code != 204 {
		t.Fatalf("exclude: %d %s", rec.Code, rec.Body.String())
	}
	if got := paths("?kind=image"); len(got) != 1 || got[0] != "/b.jpg" {
		t.Fatalf("after excluding Trips: %v", got)
	}
	if n := total(""); n != 1 {
		t.Fatalf("summary after excluding Trips: %d", n)
	}
	var list struct {
		Items []struct {
			SpaceID string `json:"space_id"`
			Path    string `json:"path"`
		} `json:"items"`
		Defaults []string `json:"defaults"`
	}
	rec = m.get("/api/photos/exclusions")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 || len(list.Items) != 1 || list.Items[0].Path != "/Trips" || len(list.Defaults) == 0 {
		t.Fatalf("exclusions: %d %s", rec.Code, rec.Body.String())
	}
	if rec := m.send("DELETE", ex+"&path="+url.QueryEscape("/Trips"), ""); rec.Code != 204 {
		t.Fatalf("include: %d %s", rec.Code, rec.Body.String())
	}
	if got := paths("?kind=image"); len(got) != 3 {
		t.Fatalf("after including Trips: %v", got)
	}
	if rec := m.send("PUT", ex+"&path=Nowhere", ""); rec.Code != 404 {
		t.Errorf("exclude a missing folder: %d", rec.Code)
	}
	if rec := m.send("PUT", "/api/photos/exclusions", ""); rec.Code != 400 {
		t.Errorf("exclude without a space: %d", rec.Code)
	}

	// The cleanup endpoint reports what it removed (nothing here: no derivative is orphaned).
	rec = m.send("POST", "/api/storage/thumbnails/cleanup", "")
	var rep struct{ Files, Bytes, Scanned int }
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil || rec.Code != 200 || rep.Files != 0 {
		t.Fatalf("cleanup: %d %s", rec.Code, rec.Body.String())
	}
}
