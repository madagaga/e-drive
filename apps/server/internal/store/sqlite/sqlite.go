// Package sqlite implements system storage on SQLite (modernc, CGO-free).
package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // driver "sqlite"

	"e-drive/internal/domain"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store groups a single write connection and a read pool.
type Store struct {
	writer *sql.DB
	reader *sql.DB
}

func dsn(path string, extra ...string) string {
	q := url.Values{}
	for _, p := range []string{
		"busy_timeout(5000)", "foreign_keys(1)", "journal_mode(WAL)", "synchronous(NORMAL)",
	} {
		q.Add("_pragma", p)
	}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return path + "?" + q.Encode()
}

// openDB opens (creating if needed) a SQLite database with the standard
// pattern: WAL, one write connection, a small read pool. migrate is applied
// on the writer before the reader pool is opened.
func openDB(ctx context.Context, path string, migrate func(context.Context, *sql.DB) error) (writer, reader *sql.DB, err error) {
	writer, err = sql.Open("sqlite", dsn(path, "_txlock", "immediate"))
	if err != nil {
		return nil, nil, fmt.Errorf("open writer: %w", err)
	}
	writer.SetMaxOpenConns(1) // single write connection
	if err := writer.PingContext(ctx); err != nil {
		writer.Close()
		return nil, nil, fmt.Errorf("ping writer: %w", err)
	}
	if err := migrate(ctx, writer); err != nil {
		writer.Close()
		return nil, nil, err
	}
	reader, err = sql.Open("sqlite", dsn(path))
	if err != nil {
		writer.Close()
		return nil, nil, fmt.Errorf("open reader: %w", err)
	}
	reader.SetMaxOpenConns(4)
	if err := reader.PingContext(ctx); err != nil {
		reader.Close()
		writer.Close()
		return nil, nil, fmt.Errorf("ping reader: %w", err)
	}
	return writer, reader, nil
}

// Open opens (creating if needed) the system database and applies the migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	writer, reader, err := openDB(ctx, path, migrate)
	if err != nil {
		return nil, err
	}
	return &Store{writer: writer, reader: reader}, nil
}

// Close closes both pools.
func (s *Store) Close() error {
	return errors.Join(s.reader.Close(), s.writer.Close())
}

func migrate(ctx context.Context, db *sql.DB) error {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db, sub,
		goose.WithGoMigrations(goose.NewGoMigration(2, &goose.GoFunc{RunTx: seedInstance}, nil)),
	)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// seedInstance (migration 2) inserts the instance UUID if it does not exist.
func seedInstance(ctx context.Context, tx *sql.Tx) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM instance`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	id, err := newUUID()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO instance (id, created_at) VALUES (?, ?)`,
		id, time.Now().UTC().Format(time.RFC3339))
	return err
}

// newUUID generates a v4 UUID via crypto/rand.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// Instance returns the instance identity.
func (s *Store) Instance(ctx context.Context) (domain.Instance, error) {
	var id, created string
	err := s.reader.QueryRowContext(ctx, `SELECT id, created_at FROM instance LIMIT 1`).Scan(&id, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Instance{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Instance{}, fmt.Errorf("query instance: %w", err)
	}
	t, err := time.Parse(time.RFC3339, created)
	if err != nil {
		return domain.Instance{}, fmt.Errorf("parse created_at: %w", err)
	}
	return domain.Instance{ID: id, CreatedAt: t}, nil
}
