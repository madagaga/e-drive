package app

import (
	"context"
	"encoding/hex"
	"fmt"

	"e-drive/internal/domain"
)

// contentIndex answers which content hashes are already stored in any space, or were deleted by the user.
type contentIndex struct {
	spaces domain.SpaceStore
	nodes  domain.NodeStores
}

var _ domain.ContentIndex = contentIndex{}

// Check implements domain.ContentIndex. A space that is not active cannot be looked at, so the answer is not
// complete while there is one, nor while files are still waiting for their hash.
func (c contentIndex) Check(ctx context.Context, hashes []string) (domain.ContentCheck, error) {
	res := domain.ContentCheck{Present: make(map[string]bool), Deleted: make(map[string]bool), Complete: true}
	raw := make([][]byte, 0, len(hashes))
	for _, h := range hashes {
		b, err := hex.DecodeString(h)
		if err != nil || len(b) != 32 {
			return res, fmt.Errorf("invalid content hash %q: %w", h, domain.ErrInvalid)
		}
		raw = append(raw, b)
	}
	spaces, err := c.spaces.ListSpaces(ctx)
	if err != nil {
		return res, fmt.Errorf("list spaces: %w", err)
	}
	for _, sp := range spaces {
		if sp.Status != domain.SpaceActive {
			res.Complete = false
			continue
		}
		ns, err := c.nodes.For(ctx, sp)
		if err != nil {
			return res, fmt.Errorf("open space %q: %w", sp.Name, err)
		}
		found, err := ns.PresentHashes(ctx, raw)
		if err != nil {
			return res, err
		}
		for _, b := range found {
			res.Present[hex.EncodeToString(b)] = true
		}
		gone, err := ns.DeletedHashes(ctx, raw)
		if err != nil {
			return res, err
		}
		for _, b := range gone {
			res.Deleted[hex.EncodeToString(b)] = true
		}
		n, err := ns.CountUnhashed(ctx)
		if err != nil {
			return res, err
		}
		res.Pending += n
	}
	for h := range res.Present { // deleted in one place, still there in another
		delete(res.Deleted, h)
	}
	if res.Pending > 0 {
		res.Complete = false
	}
	return res, nil
}
