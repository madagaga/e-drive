package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.LinkStore = (*Store)(nil)

const linkSelect = `SELECT id, token_hash, space_id, node_uuid, kind, name, password_hash, expires_at, max_downloads,
	downloads, allow_download, created_at, last_access_at, revoked_at, allow_federation, role, claimed_at, claimed_by FROM links`

func scanLink(row scanner) (domain.Link, error) {
	var (
		l                   domain.Link
		expires, created    string
		lastAccess, revoked sql.NullString
		claimed             sql.NullString
		allowDownload, fed  int
	)
	if err := row.Scan(&l.ID, &l.TokenHash, &l.SpaceID, &l.NodeUUID, &l.Kind, &l.Name, &l.PasswordHash, &expires,
		&l.MaxDownloads, &l.Downloads, &allowDownload, &created, &lastAccess, &revoked, &fed, &l.Role, &claimed, &l.ClaimedBy); err != nil {
		return domain.Link{}, err
	}
	var err error
	if l.ExpiresAt, err = time.Parse(time.RFC3339Nano, expires); err != nil {
		return domain.Link{}, fmt.Errorf("parse expires_at: %w", err)
	}
	if l.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return domain.Link{}, fmt.Errorf("parse created_at: %w", err)
	}
	l.AllowDownload = allowDownload != 0
	l.AllowFederation = fed != 0
	for _, f := range []struct {
		src sql.NullString
		dst **time.Time
	}{{lastAccess, &l.LastAccessAt}, {revoked, &l.RevokedAt}, {claimed, &l.ClaimedAt}} {
		if f.src.Valid {
			t, err := time.Parse(time.RFC3339Nano, f.src.String)
			if err != nil {
				return domain.Link{}, fmt.Errorf("parse link time: %w", err)
			}
			*f.dst = &t
		}
	}
	return l, nil
}

// CreateLink implements domain.LinkStore.
func (s *Store) CreateLink(ctx context.Context, l domain.Link) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO links (id, token_hash, space_id, node_uuid, kind, name, password_hash,
		expires_at, max_downloads, allow_download, created_at, allow_federation, role) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.ID, l.TokenHash, l.SpaceID, l.NodeUUID, l.Kind, l.Name, l.PasswordHash, formatFixed(l.ExpiresAt),
		l.MaxDownloads, boolInt(l.AllowDownload), formatFixed(l.CreatedAt), boolInt(l.AllowFederation), l.RoleOrDefault())
	if err != nil {
		return fmt.Errorf("insert link: %w", err)
	}
	return nil
}

func (s *Store) oneLink(ctx context.Context, where string, arg any) (domain.Link, error) {
	l, err := scanLink(s.reader.QueryRowContext(ctx, linkSelect+where, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Link{}, fmt.Errorf("link: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Link{}, fmt.Errorf("query link: %w", err)
	}
	return l, nil
}

// LinkByTokenHash implements domain.LinkStore.
func (s *Store) LinkByTokenHash(ctx context.Context, hash string) (domain.Link, error) {
	return s.oneLink(ctx, ` WHERE token_hash = ?`, hash)
}

// LinkByID implements domain.LinkStore.
func (s *Store) LinkByID(ctx context.Context, id string) (domain.Link, error) {
	return s.oneLink(ctx, ` WHERE id = ?`, id)
}

// ListLinks implements domain.LinkStore.
func (s *Store) ListLinks(ctx context.Context) ([]domain.Link, error) {
	rows, err := s.reader.QueryContext(ctx, linkSelect+` ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list links: %w", err)
	}
	defer rows.Close()
	var out []domain.Link
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, fmt.Errorf("scan link: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// UpdateLink implements domain.LinkStore.
func (s *Store) UpdateLink(ctx context.Context, id string, p domain.LinkPatch) (domain.Link, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		set := func(col string, v any) error {
			_, err := tx.ExecContext(ctx, `UPDATE links SET `+col+` = ? WHERE id = ?`, v, id)
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM links WHERE id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("link %q: %w", id, domain.ErrNotFound)
		}
		if p.ExpiresAt != nil {
			if err := set("expires_at", formatFixed(*p.ExpiresAt)); err != nil {
				return err
			}
		}
		if p.MaxDownloads != nil {
			if err := set("max_downloads", *p.MaxDownloads); err != nil {
				return err
			}
		}
		if p.PasswordHash != nil {
			if err := set("password_hash", *p.PasswordHash); err != nil {
				return err
			}
		}
		if p.AllowDownload != nil {
			if err := set("allow_download", boolInt(*p.AllowDownload)); err != nil {
				return err
			}
		}
		if p.AllowFederation != nil {
			if err := set("allow_federation", boolInt(*p.AllowFederation)); err != nil {
				return err
			}
		}
		if p.Role != nil {
			if err := set("role", *p.Role); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.Link{}, fmt.Errorf("update link: %w", err)
	}
	return s.LinkByID(ctx, id)
}

// SetLinkToken implements domain.LinkStore.
func (s *Store) SetLinkToken(ctx context.Context, id, tokenHash string) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE links SET token_hash = ?, revoked_at = NULL WHERE id = ?`, tokenHash, id)
	if err != nil {
		return fmt.Errorf("replace link token: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("link %q: %w", id, domain.ErrNotFound)
	}
	return nil
}

// RevokeLink implements domain.LinkStore.
func (s *Store) RevokeLink(ctx context.Context, id string, at time.Time) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE links SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?`, formatFixed(at), id)
	if err != nil {
		return fmt.Errorf("revoke link: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("link %q: %w", id, domain.ErrNotFound)
	}
	return nil
}

// SetLinkName implements domain.LinkStore.
func (s *Store) SetLinkName(ctx context.Context, id, name string) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE links SET name = ? WHERE id = ?`, name, id)
	return err
}

// ClaimDownload implements domain.LinkStore: one UPDATE, so that the single write connection serializes the
// concurrent claims and the quota cannot be exceeded.
func (s *Store) ClaimDownload(ctx context.Context, id string, now time.Time) (bool, error) {
	res, err := s.writer.ExecContext(ctx, `UPDATE links SET downloads = downloads + 1, last_access_at = ?
		WHERE id = ? AND revoked_at IS NULL AND expires_at > ? AND (max_downloads = 0 OR downloads < max_downloads)`,
		formatFixed(now), id, formatFixed(now))
	if err != nil {
		return false, fmt.Errorf("claim download: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// TouchLink implements domain.LinkStore.
func (s *Store) TouchLink(ctx context.Context, id string, at time.Time) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE links SET last_access_at = ? WHERE id = ?`, formatFixed(at), id)
	return err
}

// PurgeLinks implements domain.LinkStore.
func (s *Store) PurgeLinks(ctx context.Context, cutoff time.Time) (int, error) {
	c := formatFixed(cutoff)
	res, err := s.writer.ExecContext(ctx, `DELETE FROM links WHERE (revoked_at IS NOT NULL AND revoked_at < ?) OR expires_at < ?`, c, c)
	if err != nil {
		return 0, fmt.Errorf("purge links: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
