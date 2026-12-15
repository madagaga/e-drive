package http

import (
	"fmt"
	"testing"

	"e-drive/internal/domain"
)

func TestReceivingErrorCodes(t *testing.T) {
	for err, code := range map[error]string{
		domain.ErrReceivingDisabled: "receiving_disabled",
		// The offline error of the receiving folder is also an offline error: its own code wins.
		domain.ErrReceivingOffline:                            "receiving_offline",
		fmt.Errorf("upload: %w", domain.ErrReceivingOffline):  "receiving_offline",
		fmt.Errorf("upload: %w", domain.ErrReceivingDisabled): "receiving_disabled",
		domain.ErrOffline:                                     "offline",
	} {
		if got := errorCode(err); got != code {
			t.Errorf("errorCode(%v) = %q, want %q", err, got, code)
		}
	}
}
