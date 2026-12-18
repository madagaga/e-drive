package space

import (
	"context"

	"e-drive/internal/domain"
)

// syncMedia brings the media rows of a space up to date with the index (new and
// changed images and videos become pending work) and wakes the media service.
// It is a cheap statement of the space database; the extraction and the
// thumbnails are done later by the media workers, never here. Best effort: a
// failure is logged, the next scan retries.
func (s *Service) syncMedia(ctx context.Context, spaceID string, ns domain.NodeStore, origin string) {
	if s.cfg.TextKick != nil {
		defer s.cfg.TextKick(spaceID)
	}
	if s.cfg.HashKick != nil {
		defer s.cfg.HashKick(spaceID)
	}
	if s.cfg.DedupKick != nil {
		defer s.cfg.DedupKick(spaceID)
	}
	n, err := ns.SyncMedia(ctx, origin, s.cfg.Now().UTC())
	if err != nil {
		if ctx.Err() == nil {
			s.cfg.Log.Warn("cannot sync the media of a space", "space_id", spaceID, "err", err)
		}
		return
	}
	if n > 0 && s.cfg.MediaKick != nil {
		s.cfg.MediaKick(spaceID)
	}
}
