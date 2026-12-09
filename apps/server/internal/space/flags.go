package space

import (
	"context"
	"time"
)

// SetMasked hides (masked) or shows a file in the e-drive views: the drive listing, the photos and the search. The
// file stays on the disk, where it is still visible through SMB or any other tool. Like favourites this is index
// metadata, so it works whatever the state of the space (read-only, offline). domain.ErrNotFound if the node is
// unknown, domain.ErrInvalid for a folder.
func (s *Service) SetMasked(ctx context.Context, id, nodeID string, masked bool) error {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return err
	}
	var at *time.Time
	if masked {
		t := s.cfg.Now().UTC()
		at = &t
	}
	if err := ns.SetMasked(ctx, nodeID, at); err != nil {
		return err
	}
	if s.cfg.DedupKick != nil {
		s.cfg.DedupKick(id)
	}
	return nil
}

// SetArchived archives (archived) or unarchives a picture: it leaves the Photos timeline and shows in the Archive
// view, and stays in the drive. Same rules as SetMasked.
func (s *Service) SetArchived(ctx context.Context, id, nodeID string, archived bool) error {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return err
	}
	var at *time.Time
	if archived {
		t := s.cfg.Now().UTC()
		at = &t
	}
	return ns.SetArchived(ctx, nodeID, at)
}
