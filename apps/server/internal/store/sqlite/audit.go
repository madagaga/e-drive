package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"e-drive/internal/domain"
)

var _ domain.AuditStore = (*Store)(nil)

// fixedTimeLayout is RFC3339 UTC with nine fractional digits: always the same width, so that comparing the
// strings in SQL orders the times.
const fixedTimeLayout = "2006-01-02T15:04:05.000000000Z"

func formatFixed(t time.Time) string { return t.UTC().Format(fixedTimeLayout) }

// AddAudit implements domain.AuditStore.
func (s *Store) AddAudit(ctx context.Context, e domain.AuditEvent) error {
	if e.Details == "" {
		e.Details = "{}"
	}
	_, err := s.writer.ExecContext(ctx, `INSERT INTO audit_log (at, actor, ip, action, space_id, node_uuid, path, details, result)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		formatFixed(e.At), e.Actor, e.IP, e.Action, e.SpaceID, e.NodeUUID, e.Path, e.Details, e.Result)
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	return nil
}

// ListAudit implements domain.AuditStore.
func (s *Store) ListAudit(ctx context.Context, f domain.AuditFilter) ([]domain.AuditEvent, error) {
	var (
		where []string
		args  []any
	)
	if f.Action != "" {
		if strings.HasSuffix(f.Action, ".") {
			where = append(where, `action LIKE ? ESCAPE '\'`)
			args = append(args, escapeLike(f.Action)+"%")
		} else {
			where = append(where, `action = ?`)
			args = append(args, f.Action)
		}
	}
	if f.Actor != "" {
		where = append(where, `actor = ?`)
		args = append(args, f.Actor)
	}
	if f.Since != nil {
		where = append(where, `at >= ?`)
		args = append(args, formatFixed(*f.Since))
	}
	if f.Until != nil {
		where = append(where, `at < ?`)
		args = append(args, formatFixed(*f.Until))
	}
	if f.BeforeID > 0 {
		where = append(where, `id < ?`)
		args = append(args, f.BeforeID)
	}
	q := `SELECT id, at, actor, ip, action, space_id, node_uuid, path, details, result FROM audit_log`
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, ` AND `)
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list audit: %w", err)
	}
	defer rows.Close()
	var out []domain.AuditEvent
	for rows.Next() {
		var (
			e  domain.AuditEvent
			at string
		)
		if err := rows.Scan(&e.ID, &at, &e.Actor, &e.IP, &e.Action, &e.SpaceID, &e.NodeUUID, &e.Path, &e.Details, &e.Result); err != nil {
			return nil, fmt.Errorf("scan audit: %w", err)
		}
		if e.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("parse audit time: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// PurgeAudit implements domain.AuditStore.
func (s *Store) PurgeAudit(ctx context.Context, cutoff time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM audit_log WHERE at < ?`, formatFixed(cutoff))
	if err != nil {
		return 0, fmt.Errorf("purge audit: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
