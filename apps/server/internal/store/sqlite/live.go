package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

type liveRow struct {
	uuid, name string
	kind       string
	metaDone   bool
	taken      *time.Time
	source     string
	durationMs int64
}

func scanLive(rows interface{ Scan(...any) error }, r *liveRow, extra ...any) error {
	var done int
	var taken, dur sql.NullInt64
	var src sql.NullString
	if err := rows.Scan(append([]any{&r.uuid, &r.name, &r.kind, &done, &taken, &src, &dur}, extra...)...); err != nil {
		return err
	}
	r.metaDone, r.source, r.durationMs = done != 0, src.String, dur.Int64
	if taken.Valid {
		t := time.Unix(0, taken.Int64).UTC()
		r.taken = &t
	}
	return nil
}

const liveCols = `n.uuid, n.name, m.kind, m.meta_done, m.taken_at, m.taken_source, m.duration_ms`

// liveEligible says whether a row can take part in a Live Photo.
func liveEligible(r liveRow) bool {
	if r.kind == domain.MediaImage {
		return domain.IsLiveStill(r.name)
	}
	return domain.IsLiveVideo(r.name) && (r.durationMs == 0 || time.Duration(r.durationMs)*time.Millisecond <= domain.LivePhotoMaxDuration)
}

// liveCandidates returns the eligible files of the given kind that share the base name in a folder.
func liveCandidates(ctx context.Context, tx *sql.Tx, parent int64, base, kind string) ([]liveRow, error) {
	// Names "base.<ext>" sort between "base." and "base/".
	rows, err := tx.QueryContext(ctx, `SELECT `+liveCols+` FROM nodes n JOIN media m ON m.node_uuid = n.uuid
		WHERE n.parent_id = ? AND n.name >= ? AND n.name < ? AND n.kind = 'file' AND n.missing_since IS NULL AND m.kind = ?`,
		parent, base+".", base+"/", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []liveRow
	for rows.Next() {
		var r liveRow
		if err := scanLive(rows, &r); err != nil {
			return nil, err
		}
		if b, _ := domain.LiveBase(r.name); b == base && liveEligible(r) {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// PairLive implements domain.MediaStore.
func (d *SpaceDB) PairLive(ctx context.Context, nodeUUID string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE media SET live_with = NULL WHERE live_with = ? OR node_uuid = ?`, nodeUUID, nodeUUID); err != nil {
			return err
		}
		var s liveRow
		var parent sql.NullInt64
		var missing sql.NullInt64
		err := scanLive(tx.QueryRowContext(ctx, `SELECT `+liveCols+`, n.parent_id, n.missing_since FROM nodes n JOIN media m ON m.node_uuid = n.uuid WHERE n.uuid = ?`, nodeUUID),
			&s, &parent, &missing)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !s.metaDone || missing.Valid || !parent.Valid || !liveEligible(s) {
			return nil
		}
		base, _ := domain.LiveBase(s.name)
		other := domain.MediaVideo
		if s.kind == domain.MediaVideo {
			other = domain.MediaImage
		}
		cands, err := liveCandidates(ctx, tx, parent.Int64, base, other)
		if err != nil || len(cands) != 1 || !cands[0].metaDone {
			return err // none, ambiguous, or not processed yet (it pairs when it is)
		}
		back, err := liveCandidates(ctx, tx, parent.Int64, base, s.kind)
		if err != nil || len(back) != 1 {
			return err // the other side is ambiguous too
		}
		c := cands[0]
		if s.source == domain.TakenExif && c.source == domain.TakenExif && s.taken != nil && c.taken != nil && !domain.SameInstant(*s.taken, *c.taken) {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media SET live_with = NULL WHERE live_with = ?`, c.uuid); err != nil {
			return err
		}
		for _, p := range [][2]string{{s.uuid, c.uuid}, {c.uuid, s.uuid}} {
			if _, err := tx.ExecContext(ctx, `UPDATE media SET live_with = ? WHERE node_uuid = ?`, p[1], p[0]); err != nil {
				return fmt.Errorf("pair live photo: %w", err)
			}
		}
		return nil
	})
}
