package domain

import (
	"testing"
	"time"
)

func TestLiveBase(t *testing.T) {
	for name, want := range map[string][2]string{"IMG_1.HEIC": {"IMG_1", ".heic"}, "a.b.mov": {"a.b", ".mov"}, "noext": {"noext", ""}, ".hidden": {".hidden", ""}} {
		if b, e := LiveBase(name); b != want[0] || e != want[1] {
			t.Errorf("LiveBase(%q) = %q, %q; want %q, %q", name, b, e, want[0], want[1])
		}
	}
	if !IsLiveStill("x.HEIC") || !IsLiveStill("x.jpeg") || IsLiveStill("x.mov") || IsLiveStill("x.png") {
		t.Error("IsLiveStill")
	}
	if !IsLiveVideo("x.MOV") || !IsLiveVideo("x.mp4") || IsLiveVideo("x.webm") || IsLiveVideo("x.jpg") {
		t.Error("IsLiveVideo")
	}
}

func TestSameInstant(t *testing.T) {
	t0 := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		d    time.Duration
		want bool
	}{
		{0, true}, {2 * time.Second, true}, {-3 * time.Second, true}, {5 * time.Second, false}, {30 * time.Second, false},
		{2 * time.Hour, true}, {-5*time.Hour - 30*time.Minute + time.Second, true}, {2*time.Hour + 10*time.Second, false},
		{16 * time.Hour, false}, {7 * time.Minute, false},
	} {
		if got := SameInstant(t0, t0.Add(tc.d)); got != tc.want {
			t.Errorf("SameInstant(+%v) = %v, want %v", tc.d, got, tc.want)
		}
	}
}
