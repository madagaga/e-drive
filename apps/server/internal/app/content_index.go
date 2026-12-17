package app

import (
	"context"
	"fmt"

	"e-drive/internal/domain"
)

// contentHashLookup is implemented by the per-space node stores that index content hashes.
type contentHashLookup interface {
	PresentContentHashes(ctx context.Context, hashes []string) ([]string, error)
}

// contentIndex answers which content hashes are already stored in any active space.
type contentIndex struct {
	spaces domain.SpaceStore
	nodes  domain.NodeStores
}

var _ domain.ContentIndex = contentIndex{}

// PresentHashes implements domain.ContentIndex. Spaces that are not active are skipped.
func (c contentIndex) PresentHashes(ctx context.Context, hashes []string) (map[string]bool, error) {
	out := make(map[string]bool)
	spaces, err := c.spaces.ListSpaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("list spaces: %w", err)
	}
	for _, sp := range spaces {
		if sp.Status != domain.SpaceActive {
			continue
		}
		ns, err := c.nodes.For(ctx, sp)
		if err != nil {
			return nil, fmt.Errorf("open space %q: %w", sp.Name, err)
		}
		l, ok := ns.(contentHashLookup)
		if !ok {
			continue
		}
		found, err := l.PresentContentHashes(ctx, hashes)
		if err != nil {
			return nil, err
		}
		for _, h := range found {
			out[h] = true
		}
	}
	return out, nil
}
