package space

import (
	"context"
	"fmt"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

// dbReleaser is implemented by the node stores that can drop the database of a space.
type dbReleaser interface {
	Release(path string) error
}

// Remove forgets an offline space: its rows in the system database (see domain.SpaceRemover) and its per-space
// database (index, versions, trash records, favourites, media rows). It never touches a file in the space: the
// storage is unreachable by definition, and nothing here would delete from it anyway. Thumbnails are cached by
// content, not by space: the thumbnail cache collector reclaims the ones nothing refers to any more.
//
// Only a space that is offline is removed; an online one is refused with domain.ErrSpaceOnline (a space whose
// root has just vanished counts as offline even if no scan noticed yet).
func (s *Service) Remove(ctx context.Context, id string) error {
	if s.cfg.Remover == nil {
		return fmt.Errorf("removing a space is not available: %w", domain.ErrInvalid)
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return err
	}
	switch sp.Status {
	case domain.SpaceOffline:
	case domain.SpaceActive:
		// The status is only refreshed by scans: look at the storage itself.
		if _, derr := s.cfg.Drivers(sp); !storage.IsNotFound(derr) {
			return fmt.Errorf("space %q is online: %w", sp.Name, domain.ErrSpaceOnline)
		}
	default:
		return fmt.Errorf("space %q is %s: %w", sp.Name, sp.Status, domain.ErrSpaceOnline)
	}
	// Wait for what is running on the space (a scan, an upload being ingested) to finish.
	release, _, err := s.acquireOp(ctx, id, "remove", "", false, lockWait)
	if err != nil {
		return err
	}
	defer release()

	if err := s.cfg.Remover.RemoveSpaceData(ctx, id); err != nil {
		return fmt.Errorf("remove space %s: %w", id, err)
	}
	var derr error
	if r, ok := s.cfg.Nodes.(dbReleaser); ok {
		derr = r.Release(sp.DBPath)
	}
	s.mu.Lock()
	delete(s.states, id)
	s.mu.Unlock()
	if derr != nil {
		// The space is gone for good; a leftover file is only wasted room.
		s.cfg.Log.Warn("space removed, its database file could not be deleted", "space_id", id, "err", derr, "path", sp.DBPath)
	}
	s.cfg.Log.Info("space removed", "space_id", id, "name", sp.Name)
	return nil
}
