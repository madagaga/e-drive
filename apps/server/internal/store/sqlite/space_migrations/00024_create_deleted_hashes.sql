-- +goose Up
-- The content (BLAKE3 hash) of the files the user deleted in e-drive, so that a phone that still has one of them does
-- not send it again. It outlives the trash. A row goes away when a live file has that content again (restored, or sent
-- on purpose).
CREATE TABLE deleted_hashes (
    hash       BLOB PRIMARY KEY CHECK (length(hash) = 32),
    deleted_at INTEGER NOT NULL                     -- unix seconds
) WITHOUT ROWID;

-- +goose Down
DROP TABLE deleted_hashes;
