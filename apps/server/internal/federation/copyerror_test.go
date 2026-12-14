package federation

import (
	"fmt"
	"testing"

	"e-drive/internal/domain"
)

func TestCopyErrorCode(t *testing.T) {
	cases := []struct {
		text, code, key string
		val             any
	}{
		{ErrRemoteGone.Error(), "copy.remoteGone", "", nil},
		{ErrRemoteUnavailable.Error(), "copy.remoteUnavailable", "", nil},
		{fmt.Sprintf(copyInterrupted+"%v", ErrRemoteGone), "copy.interrupted", "error", ErrRemoteGone.Error()},
		{fmt.Sprintf("%d"+copySomeFailed, 3), "copy.someFailed", "count", 3},
	}
	for _, c := range cases {
		code, params := CopyErrorCode(c.text)
		if code != c.code || (c.key != "" && params[c.key] != c.val) {
			t.Errorf("CopyErrorCode(%q) = %q %v", c.text, code, params)
		}
		if got := jobFromDomain(domain.CopyJob{Error: c.text}); got.ErrorCode != c.code {
			t.Errorf("job error code = %q, want %q", got.ErrorCode, c.code)
		}
	}
	if code, _ := CopyErrorCode("photos/a.jpg: download: boom"); code != "" {
		t.Errorf("a free-text error has no code, got %q", code)
	}
}
