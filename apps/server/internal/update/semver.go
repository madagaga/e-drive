// Package update checks for new releases and replaces the server binary of an image install.
//
// Three channels exist: the binary (this package replaces it in the state directory), the image (the user pulls
// it) and the mobile app (the image carries it and the server offers it). A GitHub release carries the binaries and a release.json that tells which
// image and app versions the release needs.
package update

import (
	"fmt"
	"strconv"
	"strings"

	"e-drive/internal/domain"
)

// Semver is a plain X.Y.Z version. Pre-release and build suffixes are not versions of a release channel.
type Semver [3]int

// ParseSemver parses "1.2.3" or "v1.2.3". Anything else (suffixes, missing parts, signs) is refused.
func ParseSemver(s string) (Semver, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(s, ".")
	var v Semver
	if len(parts) != 3 {
		return v, fmt.Errorf("version %q is not X.Y.Z: %w", s, domain.ErrInvalid)
	}
	for i, p := range parts {
		if p == "" || len(p) > 9 || strings.TrimLeft(p, "0123456789") != "" {
			return v, fmt.Errorf("version %q is not X.Y.Z: %w", s, domain.ErrInvalid)
		}
		n, _ := strconv.Atoi(p)
		v[i] = n
	}
	return v, nil
}

// Compare returns -1, 0 or 1.
func (a Semver) Compare(b Semver) int {
	for i := range a {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return 0
}

// String formats the version without prefix.
func (a Semver) String() string { return fmt.Sprintf("%d.%d.%d", a[0], a[1], a[2]) }
