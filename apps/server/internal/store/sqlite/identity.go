package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"e-drive/internal/domain"
)

// The identity of a node is the set of rows that hang on its uuid. A node keeps its uuid when it moves to another
// space; for that, its rows travel to the database of the destination space (this file), and the references the
// system database holds on it are repointed (Store.RehomeNode).
//
// The per-space tables are copied generically, column by column, so that a column added by a later migration is
// carried along without touching this code. Both databases are migrated by the same goose migrations, hence have the
// same columns. The thumbnails are cached by content key, not by space, so the copied media row keeps its cache.

var (
	_ domain.IdentityStore = (*SpaceDB)(nil)
	_ domain.Rehomer       = (*Store)(nil)
)

// ExportIdentity implements domain.IdentityStore.
func (d *SpaceDB) ExportIdentity(ctx context.Context, nodeUUID string) (domain.NodeIdentity, error) {
	out := domain.NodeIdentity{UUID: nodeUUID, Rows: map[string][]map[string]any{}}
	for _, table := range domain.IdentityTables {
		rows, err := d.reader.QueryContext(ctx, `SELECT * FROM `+table+` WHERE node_uuid = ?`, nodeUUID)
		if err != nil {
			return out, fmt.Errorf("read %s: %w", table, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return out, err
		}
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return out, fmt.Errorf("scan %s: %w", table, err)
			}
			row := make(map[string]any, len(cols))
			for i, c := range cols {
				if c == "id" { // surrogate key of file_versions
					continue
				}
				if b, ok := vals[i].([]byte); ok {
					vals[i] = append([]byte(nil), b...)
				}
				row[c] = vals[i]
			}
			out.Rows[table] = append(out.Rows[table], row)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, fmt.Errorf("read %s: %w", table, err)
		}
	}
	var masked, archived sql.NullInt64
	err := d.reader.QueryRowContext(ctx, `SELECT masked_at, archived_at FROM nodes WHERE uuid = ?`, nodeUUID).Scan(&masked, &archived)
	if err != nil && err != sql.ErrNoRows {
		return out, fmt.Errorf("read node flags: %w", err)
	}
	out.MaskedAt, out.ArchivedAt = masked.Int64, archived.Int64
	return out, nil
}

// ImportIdentity implements domain.IdentityStore.
func (d *SpaceDB) ImportIdentity(ctx context.Context, id domain.NodeIdentity) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range domain.IdentityTables {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE node_uuid = ?`, id.UUID); err != nil {
				return fmt.Errorf("clear %s: %w", table, err)
			}
			for _, row := range id.Rows[table] {
				cols := make([]string, 0, len(row))
				marks := make([]string, 0, len(row))
				args := make([]any, 0, len(row))
				for c, v := range row {
					cols = append(cols, `"`+c+`"`)
					marks = append(marks, "?")
					args = append(args, v)
				}
				q := `INSERT INTO ` + table + ` (` + strings.Join(cols, ", ") + `) VALUES (` + strings.Join(marks, ", ") + `)`
				if _, err := tx.ExecContext(ctx, q, args...); err != nil {
					return fmt.Errorf("write %s: %w", table, err)
				}
			}
		}
		var masked, archived any
		if id.MaskedAt != 0 {
			masked = id.MaskedAt
		}
		if id.ArchivedAt != 0 {
			archived = id.ArchivedAt
		}
		if _, err := tx.ExecContext(ctx, `UPDATE nodes SET masked_at = ?, archived_at = ? WHERE uuid = ?`, masked, archived, id.UUID); err != nil {
			return fmt.Errorf("write node flags: %w", err)
		}
		return nil
	})
}

// DeleteIdentity implements domain.IdentityStore.
func (d *SpaceDB) DeleteIdentity(ctx context.Context, nodeUUID string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range domain.IdentityTables {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE node_uuid = ?`, nodeUUID); err != nil {
				return fmt.Errorf("clear %s: %w", table, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM inbox_items WHERE node_uuid = ?`, nodeUUID); err != nil {
			return fmt.Errorf("clear inbox_items: %w", err)
		}
		return nil
	})
}

// RehomeNode implements domain.Rehomer: in one transaction, every reference of the system database to the node in
// fromSpace now points to the same uuid in toSpace.
func (s *Store) RehomeNode(ctx context.Context, fromSpace, toSpace, nodeUUID string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	steps := []struct{ name, query string }{
		// A row that would collide with an existing one (the same album already lists the uuid in the destination
		// space) is left alone and removed below.
		{"album items", `UPDATE OR IGNORE album_items SET space_id = ? WHERE space_id = ? AND node_uuid = ?`},
		{"album covers", `UPDATE albums SET cover_space_id = ? WHERE cover_space_id = ? AND cover_node_uuid = ?`},
		{"links", `UPDATE links SET space_id = ? WHERE space_id = ? AND node_uuid = ?`},
		{"peer grants", `UPDATE peer_grants SET space_id = ? WHERE space_id = ? AND node_uuid = ?`},
		{"duplicate review members", `UPDATE OR IGNORE duplicate_review_members SET space_id = ? WHERE space_id = ? AND node_uuid = ?`},
		{"applied albums", `UPDATE album_applies SET space_id = ? WHERE space_id = ? AND dest_uuid = ?`},
	}
	for _, st := range steps {
		if _, err := tx.ExecContext(ctx, st.query, toSpace, fromSpace, nodeUUID); err != nil {
			return fmt.Errorf("rehome %s: %w", st.name, err)
		}
	}
	for _, q := range []string{
		`DELETE FROM album_items WHERE space_id = ? AND node_uuid = ?`,
		`DELETE FROM duplicate_review_members WHERE space_id = ? AND node_uuid = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, fromSpace, nodeUUID); err != nil {
			return fmt.Errorf("rehome leftovers: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
