package app

import (
	"bytes"
	"encoding/json"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"e-drive/internal/media/mediatest"
)

type photoItem struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Kind             string  `json:"kind"`
	LiveVideo        *string `json:"live_video"`
	Codec            *string `json:"codec"`
	ThumbFromPreview bool    `json:"thumb_from_preview"`
	ThumbStatus      string  `json:"thumb_status"`
	Distance         int     `json:"distance"`
}

func (m *mediaEnv) photos() []photoItem {
	m.t.Helper()
	rec := m.get("/api/photos?limit=100")
	if rec.Code != 200 {
		m.t.Fatalf("photos: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []photoItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		m.t.Fatal(err)
	}
	return body.Items
}

func TestEmbeddedPreviews(t *testing.T) {
	fk := &fakeThumbs{}
	m := newMediaEnv(t, fk, 1)
	prev := mediatest.JPEG(640, 480, 2, nil)
	m.write("shot.nef", mediatest.RAW(6, mediatest.JPEG(40, 30, 1, nil), prev))
	m.write("nopreview.cr2", mediatest.RAW(1, nil, nil))
	m.write("big.heic", mediatest.HEIC(mediatest.JPEG(500, 400, 3, nil), nil))
	m.write("small.heic", mediatest.HEIC(mediatest.JPEG(100, 80, 3, nil), nil))
	m.scan()

	m.waitStatus("shot.nef", "done")
	m.waitStatus("big.heic", "done")
	m.waitStatus("small.heic", "done")
	m.waitStatus("nopreview.cr2", "unsupported")

	byName := map[string]photoItem{}
	for _, p := range m.photos() {
		byName[p.Name] = p
	}
	for _, n := range []string{"shot.nef", "big.heic"} {
		if !byName[n].ThumbFromPreview {
			t.Errorf("%s: the thumbnail comes from an embedded preview, the row must say so", n)
		}
	}
	if byName["small.heic"].ThumbFromPreview {
		t.Error("small.heic: a 100 px preview is not good enough for the grid; the file itself goes to libvips")
	}
	// What the thumbnailer received: the preview with the orientation of the raw file for the NEF, the HEIC
	// itself for the small one.
	reqs, srcs := fk.requests(), fk.sources()
	sawNEF, sawSmall := false, false
	for i, r := range reqs {
		switch {
		case strings.HasSuffix(r.Src, ".jpg") && len(srcs[i]) > 0:
			img, err := jpeg.Decode(bytes.NewReader(srcs[i]))
			if err != nil {
				t.Errorf("a preview handed to the thumbnailer does not decode: %v", err)
				continue
			}
			if img.Bounds().Dx() == 640 {
				sawNEF = true
				if !bytes.Contains(srcs[i], []byte{0x12, 0x01, 3, 0, 1, 0, 0, 0, 6, 0}) {
					t.Error("the NEF preview must carry the orientation 6 of the raw file")
				}
			}
		case strings.HasSuffix(r.Src, "small.heic"):
			sawSmall = true
		}
	}
	if !sawNEF || !sawSmall {
		t.Errorf("sources seen: nef preview %v, small.heic original %v", sawNEF, sawSmall)
	}
}

func TestLivePhotoInTimeline(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 2)
	t0 := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	m.write("IMG_7001.jpg", mediatest.JPEG(64, 48, 1, &mediatest.EXIF{Taken: t0}))
	m.write("IMG_7001.mov", mediatest.MP4Codec(t0.Add(time.Second), 2*time.Second, 64, 48, 0, "hvc1"))
	m.write("lonely.jpg", mediatest.JPEG(64, 48, 2, &mediatest.EXIF{Taken: t0.Add(time.Hour)}))
	m.write("movie.mp4", mediatest.MP4Codec(t0.Add(2*time.Hour), 30*time.Second, 64, 48, 0, "avc1"))
	m.scan()
	m.waitStatus("IMG_7001.mov", "done")
	m.waitStatus("IMG_7001.jpg", "done")
	m.waitStatus("movie.mp4", "done")
	m.waitStatus("lonely.jpg", "done")

	var items []photoItem
	eventually(t, func() bool {
		items = m.photos()
		for _, p := range items {
			if p.Name == "IMG_7001.jpg" && p.LiveVideo != nil {
				return true
			}
		}
		return false
	})
	names := map[string]photoItem{}
	for _, p := range items {
		names[p.Name] = p
	}
	if len(items) != 3 || names["IMG_7001.mov"].ID != "" {
		t.Fatalf("timeline = %+v; the video of the Live Photo must be hidden", items)
	}
	vid := m.list()["IMG_7001.mov"]
	if *names["IMG_7001.jpg"].LiveVideo != vid.ID {
		t.Errorf("live_video = %q, want the id of the .mov (%q)", *names["IMG_7001.jpg"].LiveVideo, vid.ID)
	}
	if names["lonely.jpg"].LiveVideo != nil || names["movie.mp4"].LiveVideo != nil {
		t.Error("unpaired files must not carry a live video")
	}
	if c := names["movie.mp4"].Codec; c == nil || *c != "avc1" {
		t.Errorf("movie.mp4 codec = %v, want avc1", c)
	}
	rec := m.get("/api/spaces/" + m.space.ID + "/nodes/" + vid.ID + "/info")
	var info struct {
		Codec *string `json:"codec"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if info.Codec == nil || *info.Codec != "hvc1" {
		t.Errorf("info codec = %v, want hvc1", info.Codec)
	}
}

func TestSimilarPhotosEndpoint(t *testing.T) {
	fk := &fakeThumbs{webp: map[string]string{"one.jpg": "a", "two.jpg": "a2", "three.jpg": "b", "four.jpg": "c"}}
	m := newMediaEnv(t, fk, 1)
	names := []string{"one.jpg", "two.jpg", "three.jpg", "four.jpg"}
	for i, n := range names {
		m.write(n, mediatest.JPEG(64, 48, uint8(i+1), &mediatest.EXIF{Taken: time.Date(2024, 6, 1, 12, i, 0, 0, time.UTC)}))
	}
	m.scan()
	for _, n := range names {
		m.waitStatus(n, "done")
	}
	ids := map[string]string{}
	for n, v := range m.list() {
		ids[n] = v.ID
	}
	url := func(name, q string) string {
		return "/api/photos/" + m.space.ID + "/" + ids[name] + "/similar" + q
	}
	var body struct {
		Items   []photoItem `json:"items"`
		Pending bool        `json:"pending"`
	}
	eventually(t, func() bool {
		rec := m.get(url("one.jpg", ""))
		body.Items, body.Pending = nil, false
		return rec.Code == 200 && json.Unmarshal(rec.Body.Bytes(), &body) == nil && !body.Pending
	})
	if len(body.Items) != 1 || body.Items[0].Name != "two.jpg" || body.Items[0].Distance > 6 {
		t.Fatalf("similar to one.jpg = %+v, want only two.jpg (same scene, other size)", body.Items)
	}
	if rec := m.get(url("three.jpg", "?max_distance=11")); rec.Code != 200 {
		t.Fatalf("max_distance=11: %d %s", rec.Code, rec.Body.String())
	}
	for _, bad := range []string{"?max_distance=12", "?max_distance=-1", "?max_distance=x", "?limit=0"} {
		if rec := m.get(url("one.jpg", bad)); rec.Code != 400 {
			t.Errorf("%s: %d, want 400", bad, rec.Code)
		}
	}
	if rec := m.get("/api/photos/" + m.space.ID + "/nope/similar"); rec.Code != 404 {
		t.Errorf("unknown node: %d, want 404", rec.Code)
	}
	if rec := m.get("/api/photos/nospace/" + ids["one.jpg"] + "/similar"); rec.Code != 404 {
		t.Errorf("unknown space: %d, want 404", rec.Code)
	}
}
