package sqlite

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.FederationStore = (*Store)(nil)

// ---- Identity and peers -----------------------------------------------------------------------

// Identity implements domain.FederationStore.
func (s *Store) Identity(ctx context.Context) ([]byte, []byte, error) {
	read := func() (priv, pub []byte, err error) {
		err = s.reader.QueryRowContext(ctx, `SELECT private_key, public_key FROM fed_identity WHERE id = 1`).Scan(&priv, &pub)
		return
	}
	priv, pub, err := read()
	if err == nil {
		return priv, pub, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, fmt.Errorf("query identity: %w", err)
	}
	pk, sk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate instance key: %w", err)
	}
	// INSERT OR IGNORE: two concurrent first calls end up with the same key.
	if _, err := s.writer.ExecContext(ctx, `INSERT OR IGNORE INTO fed_identity (id, private_key, public_key, created_at) VALUES (1, ?, ?, ?)`,
		[]byte(sk), []byte(pk), time.Now().UTC().Format(time.RFC3339)); err != nil {
		return nil, nil, fmt.Errorf("store identity: %w", err)
	}
	priv, pub, err = read()
	if err != nil {
		return nil, nil, fmt.Errorf("query identity: %w", err)
	}
	return priv, pub, nil
}

func scanPeer(row scanner) (domain.Peer, error) {
	var p domain.Peer
	var first string
	if err := row.Scan(&p.InstanceID, &p.BaseURL, &p.PublicKey, &p.DisplayName, &first); err != nil {
		return p, err
	}
	var err error
	p.FirstSeenAt, err = time.Parse(time.RFC3339Nano, first)
	return p, err
}

const peerSelect = `SELECT instance_id, base_url, public_key, display_name, first_seen_at FROM fed_peers`

func pinPeerTx(ctx context.Context, tx *sql.Tx, p domain.Peer, now time.Time) (domain.Peer, error) {
	cur, err := scanPeer(tx.QueryRowContext(ctx, peerSelect+` WHERE instance_id = ?`, p.InstanceID))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		p.FirstSeenAt = now.UTC()
		if _, err := tx.ExecContext(ctx, `INSERT INTO fed_peers (instance_id, base_url, public_key, display_name, first_seen_at) VALUES (?, ?, ?, ?, ?)`,
			p.InstanceID, p.BaseURL, p.PublicKey, p.DisplayName, formatFixed(p.FirstSeenAt)); err != nil {
			return p, fmt.Errorf("insert peer: %w", err)
		}
		return p, nil
	case err != nil:
		return p, fmt.Errorf("query peer: %w", err)
	}
	if cur.PublicKey != p.PublicKey {
		return cur, fmt.Errorf("instance %s: %w", p.InstanceID, domain.ErrKeyMismatch)
	}
	if p.BaseURL != "" && (p.BaseURL != cur.BaseURL || p.DisplayName != cur.DisplayName) {
		if _, err := tx.ExecContext(ctx, `UPDATE fed_peers SET base_url = ?, display_name = ? WHERE instance_id = ?`,
			p.BaseURL, p.DisplayName, p.InstanceID); err != nil {
			return cur, fmt.Errorf("update peer: %w", err)
		}
		cur.BaseURL, cur.DisplayName = p.BaseURL, p.DisplayName
	}
	return cur, nil
}

// PinPeer implements domain.FederationStore.
func (s *Store) PinPeer(ctx context.Context, p domain.Peer) (out domain.Peer, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) (e error) {
		out, e = pinPeerTx(ctx, tx, p, time.Now())
		return e
	})
	return out, err
}

// GetPeer implements domain.FederationStore.
func (s *Store) GetPeer(ctx context.Context, instanceID string) (domain.Peer, error) {
	p, err := scanPeer(s.reader.QueryRowContext(ctx, peerSelect+` WHERE instance_id = ?`, instanceID))
	if errors.Is(err, sql.ErrNoRows) {
		return p, fmt.Errorf("peer %q: %w", instanceID, domain.ErrNotFound)
	}
	if err != nil {
		return p, fmt.Errorf("query peer: %w", err)
	}
	return p, nil
}

// ---- Grants -----------------------------------------------------------------------------------

const grantSelect = `SELECT id, link_id, peer_id, space_id, node_uuid, kind, name, role, expires_at, created_at, last_seen_at,
	inactive_at, inactive_notified, ended_reason, ended_at FROM peer_grants`

func parseOpt(ns sql.NullString) (*time.Time, error) {
	if !ns.Valid {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, ns.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func scanGrant(row scanner) (domain.PeerGrant, error) {
	var (
		g                                domain.PeerGrant
		created                          string
		expires, seen, inactive, endedAt sql.NullString
		notified                         int
	)
	if err := row.Scan(&g.ID, &g.LinkID, &g.PeerID, &g.SpaceID, &g.NodeUUID, &g.Kind, &g.Name, &g.Role, &expires, &created,
		&seen, &inactive, &notified, &g.EndedReason, &endedAt); err != nil {
		return g, err
	}
	var err error
	if g.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return g, fmt.Errorf("parse created_at: %w", err)
	}
	for _, f := range []struct {
		src sql.NullString
		dst **time.Time
	}{{expires, &g.ExpiresAt}, {seen, &g.LastSeenAt}, {inactive, &g.InactiveAt}, {endedAt, &g.EndedAt}} {
		if *f.dst, err = parseOpt(f.src); err != nil {
			return g, fmt.Errorf("parse grant time: %w", err)
		}
	}
	g.InactiveNotified = notified != 0
	return g, nil
}

// ClaimLink implements domain.FederationStore.
func (s *Store) ClaimLink(ctx context.Context, linkID string, peer domain.Peer, g domain.PeerGrant, now time.Time) (out domain.Peer, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if out, err = pinPeerTx(ctx, tx, peer, now); err != nil {
			return err
		}
		// One UPDATE consumes the link: a second claim (or a browser) finds it already claimed.
		res, err := tx.ExecContext(ctx, `UPDATE links SET claimed_at = ?, claimed_by = ?, last_access_at = ?
			WHERE id = ? AND claimed_at IS NULL AND revoked_at IS NULL AND expires_at > ? AND allow_federation = 1`,
			formatFixed(now), peer.InstanceID, formatFixed(now), linkID, formatFixed(now))
		if err != nil {
			return fmt.Errorf("consume link: %w", err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return domain.ErrLinkGone
		}
		var exp any
		if g.ExpiresAt != nil {
			exp = formatFixed(*g.ExpiresAt)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO peer_grants (id, link_id, peer_id, space_id, node_uuid, kind, name, role, expires_at, created_at, last_seen_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			g.ID, linkID, peer.InstanceID, g.SpaceID, g.NodeUUID, g.Kind, g.Name, g.Role, exp, formatFixed(now), formatFixed(now))
		if err != nil {
			return fmt.Errorf("insert grant: %w", err)
		}
		return nil
	})
	return out, err
}

// GetGrant implements domain.FederationStore.
func (s *Store) GetGrant(ctx context.Context, id string) (domain.PeerGrant, error) {
	g, err := scanGrant(s.reader.QueryRowContext(ctx, grantSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return g, fmt.Errorf("grant %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return g, fmt.Errorf("query grant: %w", err)
	}
	return g, nil
}

func (s *Store) listGrants(ctx context.Context, where string) ([]domain.PeerGrant, error) {
	rows, err := s.reader.QueryContext(ctx, grantSelect+where+` ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list grants: %w", err)
	}
	defer rows.Close()
	var out []domain.PeerGrant
	for rows.Next() {
		g, err := scanGrant(rows)
		if err != nil {
			return nil, fmt.Errorf("scan grant: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ListGrants implements domain.FederationStore.
func (s *Store) ListGrants(ctx context.Context) ([]domain.PeerGrant, error) {
	return s.listGrants(ctx, "")
}

// ListLiveGrants implements domain.FederationStore.
func (s *Store) ListLiveGrants(ctx context.Context) ([]domain.PeerGrant, error) {
	return s.listGrants(ctx, ` WHERE ended_reason = ''`)
}

// TouchGrant implements domain.FederationStore.
func (s *Store) TouchGrant(ctx context.Context, id string, at time.Time) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE peer_grants SET last_seen_at = ?, inactive_at = NULL, inactive_notified = 0 WHERE id = ?`, formatFixed(at), id)
	return err
}

// EndGrant implements domain.FederationStore.
func (s *Store) EndGrant(ctx context.Context, id, reason string, at time.Time) (bool, error) {
	res, err := s.writer.ExecContext(ctx, `UPDATE peer_grants SET ended_reason = ?, ended_at = ? WHERE id = ? AND ended_reason = ''`, reason, formatFixed(at), id)
	if err != nil {
		return false, fmt.Errorf("end grant: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, err := s.GetGrant(ctx, id); err != nil {
			return false, err
		}
	}
	return n == 1, nil
}

// MarkGrantInactive implements domain.FederationStore.
func (s *Store) MarkGrantInactive(ctx context.Context, id string, at time.Time) (bool, error) {
	res, err := s.writer.ExecContext(ctx, `UPDATE peer_grants SET inactive_at = COALESCE(inactive_at, ?), inactive_notified = 1
		WHERE id = ? AND ended_reason = '' AND inactive_notified = 0`, formatFixed(at), id)
	if err != nil {
		return false, fmt.Errorf("mark grant inactive: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// DeleteGrant implements domain.FederationStore.
func (s *Store) DeleteGrant(ctx context.Context, id string) error {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM peer_grants WHERE id = ? AND ended_reason <> ''`, id)
	if err != nil {
		return fmt.Errorf("delete grant: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("grant %q: %w", id, domain.ErrNotFound)
	}
	return nil
}

// ---- Remote disks (links_in) ------------------------------------------------------------------

const remoteSelect = `SELECT d.id, d.issuer_id, d.issuer_url, d.grant_id, d.name, d.kind, d.role, d.state, d.created_at, d.last_ok_at,
	d.last_error, COALESCE(p.display_name, '') FROM links_in d LEFT JOIN fed_peers p ON p.instance_id = d.issuer_id`

func scanRemote(row scanner) (domain.RemoteDisk, error) {
	var d domain.RemoteDisk
	var created string
	var ok sql.NullString
	if err := row.Scan(&d.ID, &d.IssuerID, &d.IssuerURL, &d.GrantID, &d.Name, &d.Kind, &d.Role, &d.State, &created, &ok, &d.LastError, &d.IssuerName); err != nil {
		return d, err
	}
	var err error
	if d.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return d, err
	}
	d.LastOKAt, err = parseOpt(ok)
	return d, err
}

// CreateRemoteDisk implements domain.FederationStore.
func (s *Store) CreateRemoteDisk(ctx context.Context, d domain.RemoteDisk) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO links_in (id, issuer_id, issuer_url, grant_id, name, kind, role, state, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.ID, d.IssuerID, d.IssuerURL, d.GrantID, d.Name, d.Kind, d.Role, d.State, formatFixed(d.CreatedAt))
	if err != nil {
		return fmt.Errorf("insert remote disk: %w", err)
	}
	return nil
}

// GetRemoteDisk implements domain.FederationStore.
func (s *Store) GetRemoteDisk(ctx context.Context, id string) (domain.RemoteDisk, error) {
	d, err := scanRemote(s.reader.QueryRowContext(ctx, remoteSelect+` WHERE d.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, fmt.Errorf("remote disk %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return d, fmt.Errorf("query remote disk: %w", err)
	}
	return d, nil
}

// RemoteDiskByGrant implements domain.FederationStore.
func (s *Store) RemoteDiskByGrant(ctx context.Context, issuerID, grantID string) (domain.RemoteDisk, error) {
	d, err := scanRemote(s.reader.QueryRowContext(ctx, remoteSelect+` WHERE d.issuer_id = ? AND d.grant_id = ?`, issuerID, grantID))
	if errors.Is(err, sql.ErrNoRows) {
		return d, fmt.Errorf("remote disk: %w", domain.ErrNotFound)
	}
	return d, err
}

// ListRemoteDisks implements domain.FederationStore.
func (s *Store) ListRemoteDisks(ctx context.Context) ([]domain.RemoteDisk, error) {
	rows, err := s.reader.QueryContext(ctx, remoteSelect+` ORDER BY d.name COLLATE NOCASE, d.id`)
	if err != nil {
		return nil, fmt.Errorf("list remote disks: %w", err)
	}
	defer rows.Close()
	var out []domain.RemoteDisk
	for rows.Next() {
		d, err := scanRemote(rows)
		if err != nil {
			return nil, fmt.Errorf("scan remote disk: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SetRemoteState implements domain.FederationStore.
func (s *Store) SetRemoteState(ctx context.Context, id, state, lastError string, okAt *time.Time) error {
	var ok any
	if okAt != nil {
		ok = formatFixed(*okAt)
	}
	_, err := s.writer.ExecContext(ctx, `UPDATE links_in SET state = ?, last_error = ?, last_ok_at = COALESCE(?, last_ok_at) WHERE id = ?`, state, lastError, ok, id)
	return err
}

// DeleteRemoteDisk implements domain.FederationStore.
func (s *Store) DeleteRemoteDisk(ctx context.Context, id string, ob *domain.OutboxItem) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM links_in WHERE id = ?`, id)
		if err != nil {
			return fmt.Errorf("delete remote disk: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("remote disk %q: %w", id, domain.ErrNotFound)
		}
		if ob != nil {
			if _, err := tx.ExecContext(ctx, `INSERT INTO fed_outbox (id, issuer_id, issuer_url, grant_id, created_at, next_try_at, attempts)
				VALUES (?, ?, ?, ?, ?, ?, 0)`, ob.ID, ob.IssuerID, ob.IssuerURL, ob.GrantID, formatFixed(ob.CreatedAt), formatFixed(ob.NextTryAt)); err != nil {
				return fmt.Errorf("queue release: %w", err)
			}
		}
		return nil
	})
}

// ---- Outbox -----------------------------------------------------------------------------------

// DueOutbox implements domain.FederationStore.
func (s *Store) DueOutbox(ctx context.Context, now time.Time, limit int) ([]domain.OutboxItem, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT id, issuer_id, issuer_url, grant_id, created_at, next_try_at, attempts FROM fed_outbox
		WHERE next_try_at <= ? ORDER BY next_try_at LIMIT ?`, formatFixed(now), limit)
	if err != nil {
		return nil, fmt.Errorf("list outbox: %w", err)
	}
	defer rows.Close()
	var out []domain.OutboxItem
	for rows.Next() {
		var it domain.OutboxItem
		var created, next string
		if err := rows.Scan(&it.ID, &it.IssuerID, &it.IssuerURL, &it.GrantID, &created, &next, &it.Attempts); err != nil {
			return nil, err
		}
		if it.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
			return nil, err
		}
		if it.NextTryAt, err = time.Parse(time.RFC3339Nano, next); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// RescheduleOutbox implements domain.FederationStore.
func (s *Store) RescheduleOutbox(ctx context.Context, id string, next time.Time) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE fed_outbox SET next_try_at = ?, attempts = attempts + 1 WHERE id = ?`, formatFixed(next), id)
	return err
}

// DeleteOutbox implements domain.FederationStore.
func (s *Store) DeleteOutbox(ctx context.Context, id string) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM fed_outbox WHERE id = ?`, id)
	return err
}

// PurgeOutbox implements domain.FederationStore.
func (s *Store) PurgeOutbox(ctx context.Context, cutoff time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM fed_outbox WHERE created_at < ?`, formatFixed(cutoff))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ---- Copy jobs --------------------------------------------------------------------------------

const copyJobSelect = `SELECT id, remote_disk_id, paths, space_id, dest_path, state, files, skipped, failed, folders, bytes, error,
	created_at, updated_at, finished_at FROM copy_jobs`

func scanCopyJob(row scanner) (domain.CopyJob, error) {
	var j domain.CopyJob
	var paths, created, updated string
	var finished sql.NullString
	if err := row.Scan(&j.ID, &j.DiskID, &paths, &j.SpaceID, &j.DestPath, &j.State, &j.Files, &j.Skipped, &j.Failed, &j.Folders,
		&j.Bytes, &j.Error, &created, &updated, &finished); err != nil {
		return j, err
	}
	if err := json.Unmarshal([]byte(paths), &j.Paths); err != nil {
		return j, fmt.Errorf("decode copy paths: %w", err)
	}
	var err error
	if j.Started, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return j, err
	}
	if j.Updated, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return j, err
	}
	j.Finished, err = parseOpt(finished)
	return j, err
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatFixed(*t)
}

// CreateCopyJob implements domain.FederationStore.
func (s *Store) CreateCopyJob(ctx context.Context, j domain.CopyJob) error {
	paths, err := json.Marshal(j.Paths)
	if err != nil {
		return fmt.Errorf("encode copy paths: %w", err)
	}
	_, err = s.writer.ExecContext(ctx, `INSERT INTO copy_jobs (id, remote_disk_id, paths, space_id, dest_path, state, files, skipped, failed,
		folders, bytes, error, created_at, updated_at, finished_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.DiskID, string(paths), j.SpaceID, j.DestPath, j.State, j.Files, j.Skipped, j.Failed, j.Folders, j.Bytes, j.Error,
		formatFixed(j.Started), formatFixed(j.Updated), nullTime(j.Finished))
	if err != nil {
		return fmt.Errorf("insert copy job: %w", err)
	}
	return nil
}

// UpdateCopyJob implements domain.FederationStore.
func (s *Store) UpdateCopyJob(ctx context.Context, j domain.CopyJob) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE copy_jobs SET state = ?, files = ?, skipped = ?, failed = ?, folders = ?, bytes = ?,
		error = ?, updated_at = ?, finished_at = ? WHERE id = ?`,
		j.State, j.Files, j.Skipped, j.Failed, j.Folders, j.Bytes, j.Error, formatFixed(j.Updated), nullTime(j.Finished), j.ID)
	if err != nil {
		return fmt.Errorf("update copy job: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("copy job %q: %w", j.ID, domain.ErrNotFound)
	}
	return nil
}

// GetCopyJob implements domain.FederationStore.
func (s *Store) GetCopyJob(ctx context.Context, id string) (domain.CopyJob, error) {
	j, err := scanCopyJob(s.reader.QueryRowContext(ctx, copyJobSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return j, fmt.Errorf("copy job %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return j, fmt.Errorf("query copy job: %w", err)
	}
	return j, nil
}

func (s *Store) queryCopyJobs(ctx context.Context, q string, args ...any) ([]domain.CopyJob, error) {
	rows, err := s.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list copy jobs: %w", err)
	}
	defer rows.Close()
	var out []domain.CopyJob
	for rows.Next() {
		j, err := scanCopyJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scan copy job: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// ListCopyJobs implements domain.FederationStore.
func (s *Store) ListCopyJobs(ctx context.Context, limit int) ([]domain.CopyJob, error) {
	return s.queryCopyJobs(ctx, copyJobSelect+` ORDER BY created_at DESC, id LIMIT ?`, limit)
}

// UnfinishedCopyJobs implements domain.FederationStore.
func (s *Store) UnfinishedCopyJobs(ctx context.Context) ([]domain.CopyJob, error) {
	return s.queryCopyJobs(ctx, copyJobSelect+` WHERE state IN ('queued', 'running') ORDER BY created_at, id`)
}

// PruneCopyJobs implements domain.FederationStore.
func (s *Store) PruneCopyJobs(ctx context.Context, cutoff time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM copy_jobs WHERE finished_at IS NOT NULL AND finished_at < ?`, formatFixed(cutoff))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ---- Replay cache -----------------------------------------------------------------------------

// RememberNonce implements domain.FederationStore.
func (s *Store) RememberNonce(ctx context.Context, keyID, nonce string, expires time.Time) (bool, error) {
	res, err := s.writer.ExecContext(ctx, `INSERT INTO fed_nonces (key_id, nonce, expires_at) VALUES (?, ?, ?) ON CONFLICT (key_id, nonce) DO NOTHING`,
		keyID, nonce, formatFixed(expires))
	if err != nil {
		return false, fmt.Errorf("record nonce: %w", err)
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// PruneNonces implements domain.FederationStore.
func (s *Store) PruneNonces(ctx context.Context, now time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM fed_nonces WHERE expires_at < ?`, formatFixed(now))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
