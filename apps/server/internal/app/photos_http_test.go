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
