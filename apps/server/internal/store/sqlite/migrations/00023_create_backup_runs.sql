-- +goose Up
-- History of the backup runs (PLAN D45): the nightly database copies and the integrated snapshot backup.
-- Timestamps are RFC3339 UTC with milliseconds, like the audit log.
CREATE TABLE backup_runs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    kind        TEXT NOT NULL,
    started_at  TEXT NOT NULL,
    finished_at TEXT NOT NULL,
    result      TEXT NOT NULL,
    snapshot    TEXT NOT NULL DEFAULT '',
    bytes       INTEGER NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX backup_runs_kind ON backup_runs (kind, id);

-- +goose Down
DROP TABLE backup_runs;
