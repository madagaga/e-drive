package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pressly/goose/v3"

	"e-drive/internal/domain"
)

//go:embed space_migrations/*.sql
var spaceMigrationsFS embed.FS

// SpaceDB is the database of one space (spaces/<id>.db).
type SpaceDB struct {
	writer *sql.DB
	reader *sql.DB
}

var _ domain.NodeStore = (*SpaceDB)(nil)

// OpenSpaceDB opens (creating and migrating if needed) a per-space database.
func OpenSpaceDB(ctx context.Context, path string) (*SpaceDB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("create space db dir: %w", err)
	}
	writer, reader, err := openDB(ctx, path, migrateSpace)
	if err != nil {
		return nil, err
	}
	return &SpaceDB{writer: writer, reader: reader}, nil
}

// Close closes both pools.
func (d *SpaceDB) Close() error {
	return errors.Join(d.reader.Close(), d.writer.Close())
}

func migrateSpace(ctx context.Context, db *sql.DB) error {
	sub, err := fs.Sub(spaceMigrationsFS, "space_migrations")
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	if err != nil {
		return fmt.Errorf("goose provider (space): %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrate space db: %w", err)
	}
	return nil
}

func scanNode(row scanner) (domain.Node, error) {
	var (
		n                domain.Node
		parent           sql.NullInt64
		mtime            int64
		hash             sql.NullString
		fileID, quick    sql.NullString
		missing          sql.NullInt64
		created, updated string
	)
	if err := row.Scan(&n.ID, &n.UUID, &parent, &n.Kind, &n.Name, &n.Size, &mtime, &hash, &created, &updated,
		&fileID, &quick, &missing); err != nil {
		return domain.Node{}, err
	}
	if parent.Valid {
		v := parent.Int64
		n.ParentID = &v
	}
	if hash.Valid {
		v := hash.String
		n.ContentHash = &v
	}
	n.FileID, n.QuickHash = fileID.String, quick.String
	if missing.Valid {
		t := time.Unix(0, missing.Int64).UTC()
		n.MissingSince = &t
	}
	n.Mtime = time.Unix(0, mtime).UTC()
	var err error
	if n.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return domain.Node{}, fmt.Errorf("parse created_at: %w", err)
	}
	if n.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return domain.Node{}, fmt.Errorf("parse updated_at: %w", err)
	}
	return n, nil
}

// Root returns the root node.
func (d *SpaceDB) Root(ctx context.Context) (domain.Node, error) {
	n, err := scanNode(d.reader.QueryRowContext(ctx, qNodeRoot))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Node{}, fmt.Errorf("root node: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Node{}, fmt.Errorf("query root: %w", err)
	}
	return n, nil
}

// GetChild returns the child of parentID with the given name.
func (d *SpaceDB) GetChild(ctx context.Context, parentID int64, name string) (domain.Node, error) {
	n, err := scanNode(d.reader.QueryRowContext(ctx, qNodeChild, parentID, name))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Node{}, fmt.Errorf("node %q: %w", name, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Node{}, fmt.Errorf("query node: %w", err)
	}
	return n, nil
}

// ListChildren returns the children of a node ordered by name.
func (d *SpaceDB) ListChildren(ctx context.Context, parentID int64) ([]domain.Node, error) {
	rows, err := d.reader.QueryContext(ctx, qNodeChildren, parentID)
	if err != nil {
		return nil, fmt.Errorf("list children: %w", err)
	}
	defer rows.Close()
	var out []domain.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// execer is what *sql.Tx offers to the statement helpers.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func upsertTx(ctx context.Context, tx execer, n domain.Node) (domain.Node, domain.Change, error) {
	if n.ParentID == nil || n.Name == "" {
		return domain.Node{}, domain.Unchanged, fmt.Errorf("upsert needs a parent and a name: %w", domain.ErrInvalid)
	}
	if n.Kind != domain.KindFile && n.Kind != domain.KindFolder {
		return domain.Node{}, domain.Unchanged, fmt.Errorf("unknown node kind %q: %w", n.Kind, domain.ErrInvalid)
	}
	existing, err := scanNode(tx.QueryRowContext(ctx, qNodeChild, *n.ParentID, n.Name))
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return domain.Node{}, domain.Unchanged, fmt.Errorf("query node: %w", err)
	}
	nowT := time.Now()
	now := formatTime(nowT)
	switch {
	case found && existing.Kind == n.Kind:
		if existing.Size == n.Size && existing.Mtime.UnixNano() == n.Mtime.UnixNano() {
			fid, qh := existing.FileID, existing.QuickHash
			if n.FileID != "" {
				fid = n.FileID
			}
			if n.QuickHash != "" {
				qh = n.QuickHash
			}
			if fid == existing.FileID && qh == existing.QuickHash && existing.MissingSince == nil {
				return existing, domain.Unchanged, nil
			}
			// Same content: refresh the identity and revive a tombstone, without reporting a change.
			if _, err := tx.ExecContext(ctx, qNodeIdent, nullable(fid), nullable(qh), existing.ID); err != nil {
				return domain.Node{}, domain.Unchanged, fmt.Errorf("update node identity: %w", err)
			}
			existing.FileID, existing.QuickHash, existing.MissingSince = fid, qh, nil
			return existing, domain.Unchanged, nil
		}
		if _, err := tx.ExecContext(ctx, qNodeUpdate, n.Size, n.Mtime.UnixNano(), now,
			nullable(n.FileID), nullable(n.QuickHash), existing.ID); err != nil {
			return domain.Node{}, domain.Unchanged, fmt.Errorf("update node: %w", err)
		}
		existing.Size, existing.Mtime = n.Size, n.Mtime.UTC()
		existing.FileID, existing.QuickHash, existing.MissingSince, existing.UpdatedAt = n.FileID, n.QuickHash, nil, nowT.UTC()
		return existing, domain.Updated, nil
	}
	if found { // kind changed: replace the node (cascades to descendants)
		if _, err := tx.ExecContext(ctx, qNodeDelete, existing.ID); err != nil {
			return domain.Node{}, domain.Unchanged, fmt.Errorf("replace node: %w", err)
		}
	}
	uuid, err := newUUID()
	if err != nil {
		return domain.Node{}, domain.Unchanged, err
	}
	res, err := tx.ExecContext(ctx, qNodeInsert, uuid, *n.ParentID, n.Kind, n.Name, n.Size,
		n.Mtime.UnixNano(), now, now, nullable(n.FileID), nullable(n.QuickHash))
	if err != nil {
		return domain.Node{}, domain.Unchanged, fmt.Errorf("insert node: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Node{}, domain.Unchanged, fmt.Errorf("insert node: %w", err)
	}
	parent := *n.ParentID
	return domain.Node{
		ID: id, UUID: uuid, ParentID: &parent, Kind: n.Kind, Name: n.Name, Size: n.Size, Mtime: n.Mtime.UTC(),
		FileID: n.FileID, QuickHash: n.QuickHash, CreatedAt: nowT.UTC(), UpdatedAt: nowT.UTC(),
	}, domain.Created, nil
}

func moveTx(ctx context.Context, tx execer, id, parentID int64, name string, size int64, mtime time.Time, fileID, quickHash string) error {
	if name == "" {
		return fmt.Errorf("move needs a name: %w", domain.ErrInvalid)
	}
	_, err := tx.ExecContext(ctx, qNodeMove, parentID, name, size, mtime.UnixNano(), formatTime(time.Now()),
		nullable(fileID), nullable(quickHash), id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return fmt.Errorf("move node %d to %q: %w", id, name, domain.ErrConflict)
		}
		return fmt.Errorf("move node %d: %w", id, err)
	}
	return nil
}

func markMissingTx(ctx context.Context, tx execer, ids []int64, at time.Time) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, qNodeMissing, at.UnixNano(), id); err != nil {
			return fmt.Errorf("mark node %d missing: %w", id, err)
		}
	}
	return nil
}

func deleteTx(ctx context.Context, tx execer, ids []int64) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, qNodeDelete, id); err != nil {
			return fmt.Errorf("delete node %d: %w", id, err)
		}
	}
	return nil
}

// inTx runs fn in one write transaction.
func (d *SpaceDB) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := d.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// Upsert implements domain.NodeStore.
func (d *SpaceDB) Upsert(ctx context.Context, n domain.Node) (out domain.Node, change domain.Change, err error) {
	err = d.inTx(ctx, func(tx *sql.Tx) (e error) {
		out, change, e = upsertTx(ctx, tx, n)
		return e
	})
	return out, change, err
}

// Move re-parents and renames a node, keeping its id and uuid; it also clears a tombstone.
func (d *SpaceDB) Move(ctx context.Context, id, parentID int64, name string, size int64, mtime time.Time, fileID, quickHash string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error { return moveTx(ctx, tx, id, parentID, name, size, mtime, fileID, quickHash) })
}

// MarkMissing tombstones the nodes (those already tombstoned keep their date).
func (d *SpaceDB) MarkMissing(ctx context.Context, ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	return d.inTx(ctx, func(tx *sql.Tx) error { return markMissingTx(ctx, tx, ids, at) })
}

// DeleteMany deletes nodes (descendants cascade) in a single transaction.
func (d *SpaceDB) DeleteMany(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return d.inTx(ctx, func(tx *sql.Tx) error { return deleteTx(ctx, tx, ids) })
}

// batchSize and batchMaxAge bound one scan transaction: it is committed (and
// the single write connection released, so that a small write such as a
// favourite toggle gets through) after batchSize operations or batchMaxAge,
// whichever comes first.
const (
	batchSize   = 500
	batchMaxAge = 100 * time.Millisecond
)

// batch groups the writes of a scan into transactions of batchSize operations.
// The transaction is opened lazily and closed by Flush, so that the single
// write connection is free between batches.
type batch struct {
	d   *SpaceDB
	tx  *sql.Tx
	ops int
	at  time.Time // when tx was opened
}

var _ domain.NodeBatch = (*batch)(nil)

// Batch implements domain.NodeStore.
func (d *SpaceDB) Batch() domain.NodeBatch { return &batch{d: d} }

func (b *batch) begin(ctx context.Context) error {
	if b.tx != nil {
		return nil
	}
	// Detached from ctx: canceling a scan must not roll back what was already written.
	tx, err := b.d.writer.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return fmt.Errorf("begin batch: %w", err)
	}
	b.tx, b.at = tx, time.Now()
	return nil
}

// Yield commits the pending transaction when it has been open for batchMaxAge,
// so that it is not held across slow disk reads between two writes.
func (b *batch) Yield(ctx context.Context) error {
	if b.tx != nil && time.Since(b.at) >= batchMaxAge {
		return b.Flush(ctx)
	}
	return nil
}

func (b *batch) after(ctx context.Context, n int) error {
	b.ops += n
	if b.ops >= batchSize || time.Since(b.at) >= batchMaxAge {
		return b.Flush(ctx)
	}
	return nil
}

// Flush commits the pending operations.
func (b *batch) Flush(context.Context) error {
	if b.tx == nil {
		return nil
	}
	tx := b.tx
	b.tx, b.ops = nil, 0
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit batch: %w", err)
	}
	return nil
}

func (b *batch) Upsert(ctx context.Context, n domain.Node) (domain.Node, domain.Change, error) {
	if err := b.begin(ctx); err != nil {
		return domain.Node{}, domain.Unchanged, err
	}
	out, change, err := upsertTx(ctx, b.tx, n)
	if err != nil {
		return out, change, err
	}
	return out, change, b.after(ctx, 1)
}

func (b *batch) Move(ctx context.Context, id, parentID int64, name string, size int64, mtime time.Time, fileID, quickHash string) error {
	if err := b.begin(ctx); err != nil {
		return err
	}
	if err := moveTx(ctx, b.tx, id, parentID, name, size, mtime, fileID, quickHash); err != nil {
		return err
	}
	return b.after(ctx, 1)
}

func (b *batch) MarkMissing(ctx context.Context, ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	for len(ids) > 0 {
		n := min(len(ids), batchSize)
		if err := b.begin(ctx); err != nil {
			return err
		}
		if err := markMissingTx(ctx, b.tx, ids[:n], at); err != nil {
			return err
		}
		if err := b.after(ctx, n); err != nil {
			return err
		}
		ids = ids[n:]
	}
	return nil
}

func (b *batch) DeleteMany(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	for len(ids) > 0 {
		n := min(len(ids), batchSize)
		if err := b.begin(ctx); err != nil {
			return err
		}
		if err := deleteTx(ctx, b.tx, ids[:n]); err != nil {
			return err
		}
		if err := b.after(ctx, n); err != nil {
			return err
		}
		ids = ids[n:]
	}
	return nil
}

// CountNodes returns the number of nodes excluding the root.
func (d *SpaceDB) CountNodes(ctx context.Context) (int, error) {
	var n int
	if err := d.reader.QueryRowContext(ctx, qNodeCount).Scan(&n); err != nil {
		return 0, fmt.Errorf("count nodes: %w", err)
	}
	return n, nil
}

// qUsage sums the live files, the archived versions and the trashed entries in one statement.
const qUsage = `SELECT
	(SELECT COALESCE(SUM(size), 0) FROM nodes WHERE kind = 'file' AND missing_since IS NULL),
	(SELECT COALESCE(SUM(size), 0) FROM file_versions),
	(SELECT COALESCE(SUM(size), 0) FROM trash)`

// Usage implements domain.NodeStore.
func (d *SpaceDB) Usage(ctx context.Context) (domain.SpaceUsage, error) {
	var u domain.SpaceUsage
	if err := d.reader.QueryRowContext(ctx, qUsage).Scan(&u.Files, &u.Versions, &u.Trash); err != nil {
		return domain.SpaceUsage{}, fmt.Errorf("sum space usage: %w", err)
	}
	return u, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ListSubtreeIDs returns the ids of all descendants of a node (excluded).
func (d *SpaceDB) ListSubtreeIDs(ctx context.Context, id int64) ([]int64, error) {
	rows, err := d.reader.QueryContext(ctx, qNodeSubtree, id)
	if err != nil {
		return nil, fmt.Errorf("list subtree: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetNodes returns the nodes with the given ids (tombstones included); unknown ids are ignored.
func (d *SpaceDB) GetNodes(ctx context.Context, ids []int64) ([]domain.Node, error) {
	out := make([]domain.Node, 0, len(ids))
	for start := 0; start < len(ids); start += 500 {
		chunk := ids[start:min(start+500, len(ids))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		q := qNodeByIDs + "(?" + strings.Repeat(",?", len(chunk)-1) + ")"
		rows, err := d.reader.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, fmt.Errorf("get nodes: %w", err)
		}
		for rows.Next() {
			n, err := scanNode(rows)
			if err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan node: %w", err)
			}
			out = append(out, n)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// ListMissing returns the tombstoned nodes of the space and everything below them.
func (d *SpaceDB) ListMissing(ctx context.Context) ([]domain.Node, error) {
	rows, err := d.reader.QueryContext(ctx, qNodeAllMiss)
	if err != nil {
		return nil, fmt.Errorf("list missing: %w", err)
	}
	defer rows.Close()
	var out []domain.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// SpaceDBs caches the open per-space databases. It implements domain.NodeStores.
type SpaceDBs struct {
	mu  sync.Mutex
	dbs map[string]*SpaceDB // by db path
}

var _ domain.NodeStores = (*SpaceDBs)(nil)

// NewSpaceDBs creates an empty registry.
func NewSpaceDBs() *SpaceDBs { return &SpaceDBs{dbs: map[string]*SpaceDB{}} }

// For returns the node store of a space, creating and migrating its database
// when the file is missing (rebuild by scan starts from there). If the file
// was deleted while a connection was cached, the cached handle is discarded.
func (r *SpaceDBs) For(ctx context.Context, s domain.Space) (domain.NodeStore, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if db, ok := r.dbs[s.DBPath]; ok {
		if _, err := os.Stat(s.DBPath); err == nil {
			return db, nil
		}
		_ = db.Close()
		delete(r.dbs, s.DBPath)
	}
	db, err := OpenSpaceDB(ctx, s.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open space db %s: %w", s.ID, err)
	}
	r.dbs[s.DBPath] = db
	return db, nil
}

// Close closes all open databases.
func (r *SpaceDBs) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var errs []error
	for k, db := range r.dbs {
		errs = append(errs, db.Close())
		delete(r.dbs, k)
	}
	return errors.Join(errs...)
}

// Release closes the cached database at path (if open) and deletes its files. A missing file is not an error.
func (r *SpaceDBs) Release(path string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var errs []error
	if db, ok := r.dbs[path]; ok {
		errs = append(errs, db.Close())
		delete(r.dbs, path)
	}
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
