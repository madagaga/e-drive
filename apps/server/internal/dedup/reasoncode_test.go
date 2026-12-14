package dedup

import "testing"

func TestReasonCodeCoversEveryReason(t *testing.T) {
	want := map[string]string{
		ReasonAlbum: "album", ReasonFavorite: "favorite", ReasonResolution: "resolution", ReasonMetadata: "metadata",
		ReasonOldest: "oldest", ReasonShortPath: "shortPath", ReasonFirst: "first",
	}
	for reason, code := range want {
		if got := ReasonCode(reason); got != code {
			t.Errorf("ReasonCode(%q) = %q, want %q", reason, got, code)
		}
	}
	if ReasonCode("something else") != "" {
		t.Error("an unknown reason has no code")
	}
}
