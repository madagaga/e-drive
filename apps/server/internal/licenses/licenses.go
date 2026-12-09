// Package licenses embeds THIRD_PARTY_NOTICES.md, the notices of the third-party code shipped with the binary.
//
// The file is a generated copy of the one at the repository root (scripts/gen-notices.sh writes both; it must live
// inside the module to be embedded).
package licenses

import (
	_ "embed"
)

//go:embed THIRD_PARTY_NOTICES.md
var notices string

// Text returns the third-party notices (Markdown).
func Text() string { return notices }
