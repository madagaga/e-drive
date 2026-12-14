package backup

import "testing"

func TestErrorCode(t *testing.T) {
	cases := []struct {
		text, code, key, val string
	}{
		{noteCanceled, "canceled", "", ""},
		{noteWarnings + "a; b", "warnings", "details", "a; b"},
		{noteSkipped + "x and 2 more", "skipped", "details", "x and 2 more"},
	}
	for _, c := range cases {
		code, params := ErrorCode(c.text)
		if code != c.code || (c.key != "" && params[c.key] != c.val) {
			t.Errorf("ErrorCode(%q) = %q %v", c.text, code, params)
		}
	}
	if code, _ := ErrorCode("rsync: connection refused"); code != "" {
		t.Errorf("a free-text error has no code, got %q", code)
	}
}
