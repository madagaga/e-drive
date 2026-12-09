package http

import (
	"fmt"
	"testing"

	"e-drive/internal/domain"
)

func TestErrorCodeReadOnly(t *testing.T) {
	err := fmt.Errorf("create folder: %w", domain.ErrReadOnly)
	if got := errorCode(err); got != "read_only" {
		t.Fatalf("code = %q", got)
	}
}
