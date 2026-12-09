package space

import (
	"context"
	"fmt"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

// NormalizeName returns name in Unicode NFC. It is applied to the names of
// entries created through e-drive (uploads, new folders). Names that come from
// the disk are indexed exactly as they are: user files are never renamed.
func NormalizeName(name string) string { return norm.NFC.String(name) }

// foldName is the comparison key of case-insensitive name collisions.
func foldName(name string) string { return cases.Fold().String(norm.NFC.String(name)) }

// checkCaseCollision fails with domain.ErrCaseCollision when a sibling of the
// new entry has a different name that is equal to it once case and Unicode
// normalization are ignored (it would be the same file on Windows, macOS and
// most SMB shares). An identical name is not a case collision.
func checkCaseCollision(ctx context.Context, drv storage.Driver, parent, name string) error {
	return checkCaseCollisionExcept(ctx, drv, parent, name, "")
}

// checkCaseCollisionExcept is checkCaseCollision ignoring the sibling called
// except (the entry being renamed, whose old name is not a collision).
func checkCaseCollisionExcept(ctx context.Context, drv storage.Driver, parent, name, except string) error {
	objs, _, err := drv.List(ctx, parent, "")
	if err != nil {
		return fmt.Errorf("list %q: %w", parent, err)
	}
	key := foldName(name)
	for _, o := range objs {
		if o.Name != name && o.Name != except && foldName(o.Name) == key {
			return fmt.Errorf("%q collides with existing %q (set allow_case_collision to create it anyway): %w",
				name, o.Name, domain.ErrCaseCollision)
		}
	}
	return nil
}
