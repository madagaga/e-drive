package licenses

import (
	"os"
	"strings"
	"testing"
)

func TestTextIsEmbedded(t *testing.T) {
	if !strings.HasPrefix(Text(), "# Third-party notices") {
		t.Fatalf("unexpected embedded notices: %.60q", Text())
	}
}

// The embedded file is a copy of the one at the repository root: they must not drift apart.
func TestMatchesRepositoryRoot(t *testing.T) {
	root, err := os.ReadFile("../../../../THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Skip("repository root not available (build outside the repository)")
	}
	if string(root) != Text() {
		t.Fatal("THIRD_PARTY_NOTICES.md at the repository root differs from the embedded copy: run scripts/gen-notices.sh")
	}
}
