-- +goose Up
-- Moves of files and folders to another space ("Move to another space..."). A job copies the trees, verifies them,
-- transfers the identity of the nodes and deletes the source. Jobs left queued or running by a restart are resumed at
-- startup. items is a JSON array of {path, dest_name}; the spaces have no foreign key on purpose (a job outlives them).
CREATE TABLE move_jobs (
    id            TEXT PRIMARY KEY,
    src_space_id  TEXT NOT NULL,
    dest_space_id TEXT NOT NULL,
    dest_path     TEXT NOT NULL,
    items         TEXT NOT NULL,
    state         TEXT NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed', 'canceled')),
    files         INTEGER NOT NULL DEFAULT 0,
    folders       INTEGER NOT NULL DEFAULT 0,
    failed        INTEGER NOT NULL DEFAULT 0,
    bytes         INTEGER NOT NULL DEFAULT 0,
    error         TEXT NOT NULL DEFAULT '',
    error_code    TEXT NOT NULL DEFAULT '',
    error_params  TEXT NOT NULL DEFAULT '',
    origin        TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    finished_at   TEXT
);
CREATE INDEX move_jobs_created ON move_jobs (created_at);

-- The progress of each file of a job: where its copy goes and how far it got, so that a resumed job picks up its own
-- work. phase is 'copying' (destination reserved) or 'copied' (verified, identity transferred, source left to delete).
CREATE TABLE move_job_files (
    job_id    TEXT NOT NULL REFERENCES move_jobs (id) ON DELETE CASCADE,
    src_path  TEXT NOT NULL,
    dest_path TEXT NOT NULL,
    phase     TEXT NOT NULL CHECK (phase IN ('copying', 'copied')),
    size      INTEGER NOT NULL DEFAULT 0,
    mtime     INTEGER NOT NULL DEFAULT 0, -- unix nanoseconds, modification time of the source when it was verified
    hash      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (job_id, src_path)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE move_job_files;
DROP TABLE move_jobs;
