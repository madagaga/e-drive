package domain

import (
	"context"
	"time"
)

// Kinds of backup runs.
const (
	BackupKindDB    = "db"    // consistent copies of the databases
	BackupKindRsync = "rsync" // integrated snapshot backup to another disk or machine
)

// Results of a backup run.
const (
	BackupOK       = "ok"
	BackupError    = "error"
	BackupCanceled = "canceled"
)

// BackupRun is the record of one finished backup run.
type BackupRun struct {
	ID         int64
	Kind       string
	StartedAt  time.Time
	FinishedAt time.Time
	Result     string
	// Snapshot is the name of the snapshot (rsync) or of the copy (db) that the run produced.
	Snapshot string
	// Bytes is the amount of data written: transferred bytes (rsync) or size of the copies (db).
	Bytes int64
	// Error is why the run failed or was canceled ("" when it succeeded).
	Error string
}

// BackupStore keeps the history of the backup runs in the system database.
type BackupStore interface {
	AddBackupRun(ctx context.Context, r BackupRun) (int64, error)
	// ListBackupRuns returns the runs of a kind, newest first.
	ListBackupRuns(ctx context.Context, kind string, limit int) ([]BackupRun, error)
	// PurgeBackupRuns keeps the newest keep runs of each kind.
	PurgeBackupRuns(ctx context.Context, keep int) error
}
