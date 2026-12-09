package dedup

import (
	"testing"
	"time"
)

func TestSuggest(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		sigs   []Signals
		want   int
		reason string
	}{
		{"album beats everything", []Signals{{Path: "a/b", Width: 4000, Height: 3000}, {Path: "a/long/path", Width: 100, Height: 100, Albums: 1}}, 1, ReasonAlbum},
		{"favourite", []Signals{{Path: "a"}, {Path: "bb", Favorite: true}}, 1, ReasonFavorite},
		{"resolution", []Signals{{Path: "a", Width: 100, Height: 100}, {Path: "b", Width: 200, Height: 100}}, 1, ReasonResolution},
		{"metadata", []Signals{{Path: "a", Width: 10, Height: 10}, {Path: "b", Width: 10, Height: 10, ExifScore: 3}}, 1, ReasonMetadata},
		{"oldest", []Signals{{Path: "a", Time: t0.Add(time.Hour)}, {Path: "b", Time: t0}}, 1, ReasonOldest},
		{"shortest path", []Signals{{Path: "long/path/x.jpg", Time: t0}, {Path: "x.jpg", Time: t0}}, 1, ReasonShortPath},
		{"alphabetical", []Signals{{Path: "b.jpg"}, {Path: "a.jpg"}}, 1, ReasonFirst},
		{"three copies, the reason is the first decisive criterion", []Signals{
			{Path: "x", Width: 10, Height: 10}, {Path: "y", Width: 20, Height: 10, ExifScore: 1}, {Path: "z", Width: 20, Height: 10}}, 1, ReasonResolution},
	}
	for _, c := range cases {
		idx, reason := Suggest(c.sigs)
		if idx != c.want || reason != c.reason {
			t.Errorf("%s: got %d %q, want %d %q", c.name, idx, reason, c.want, c.reason)
		}
	}
	if idx, _ := Suggest(nil); idx != -1 {
		t.Error("nothing to suggest")
	}
}
