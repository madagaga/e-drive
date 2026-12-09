-- +goose Up
-- Google Takeout import (PLAN 4.4.7): the jobs, and the outcome of each archive entry of a job, which is what makes
-- an interrupted job resumable without importing a file twice. The entries of a finished job are deleted once its
-- report is stored. Timestamps are RFC3339 UTC with milliseconds, like the audit log.
CREATE TABLE import_jobs (
    id          TEXT PRIMARY KEY,
    mode        TEXT NOT NULL,
    dry_run     INTEGER NOT NULL DEFAULT 0,
    source      TEXT NOT NULL,
    rules       TEXT NOT NULL,
    status      TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    started_at  TEXT NOT NULL,
    finished_at TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT '',
    report      TEXT NOT NULL DEFAULT ''
);

CREATE TABLE import_entries (
    job_id    TEXT NOT NULL REFERENCES import_jobs (id) ON DELETE CASCADE,
    archive   TEXT NOT NULL,
    path      TEXT NOT NULL,
    size      INTEGER NOT NULL,
    outcome   TEXT NOT NULL,
    album     TEXT NOT NULL DEFAULT '',
    space_id  TEXT NOT NULL DEFAULT '',
    node_uuid TEXT NOT NULL DEFAULT '',
    dest      TEXT NOT NULL DEFAULT '',
    error     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (job_id, archive, path)
) WITHOUT ROWID;

-- The album created for a name by a job, so that finishing a resumed job does not create it twice.
CREATE TABLE import_albums (
    job_id   TEXT NOT NULL REFERENCES import_jobs (id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    album_id TEXT NOT NULL,
    PRIMARY KEY (job_id, name)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE import_albums;
DROP TABLE import_entries;
DROP TABLE import_jobs;
