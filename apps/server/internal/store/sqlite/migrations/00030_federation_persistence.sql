-- +goose Up
-- Federation: the copy jobs ("Copy to my e-drive") and the replay cache of the signatures survive a restart.

-- Recipient side. Jobs left queued or running by a restart are resumed at startup. paths is a JSON array of the paths
-- (relative to the share) the job copies; remote_disk_id has no foreign key on purpose: a job outlives its disk.
CREATE TABLE copy_jobs (
    id             TEXT PRIMARY KEY,
    remote_disk_id TEXT NOT NULL,
    paths          TEXT NOT NULL,
    space_id       TEXT NOT NULL,
    dest_path      TEXT NOT NULL,
    state          TEXT NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed', 'canceled')),
    files          INTEGER NOT NULL DEFAULT 0,
    skipped        INTEGER NOT NULL DEFAULT 0,
    failed         INTEGER NOT NULL DEFAULT 0,
    folders        INTEGER NOT NULL DEFAULT 0,
    bytes          INTEGER NOT NULL DEFAULT 0,
    error          TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    finished_at    TEXT
);
CREATE INDEX copy_jobs_created ON copy_jobs (created_at);

-- Issuer side: the nonces of the verified signatures, until their time window is over. The primary key is the replay
-- check (insert-or-fail).
CREATE TABLE fed_nonces (
    key_id     TEXT NOT NULL,
    nonce      TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    PRIMARY KEY (key_id, nonce)
) WITHOUT ROWID;
CREATE INDEX fed_nonces_expires ON fed_nonces (expires_at);

-- +goose Down
DROP TABLE fed_nonces;
DROP TABLE copy_jobs;
