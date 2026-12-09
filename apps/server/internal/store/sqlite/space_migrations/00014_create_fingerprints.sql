-- +goose Up
-- L4: duplicates.
--   masked_at    unix nanoseconds: the file is hidden from the e-drive views (drive listing, photos, search); it stays on disk
--   archived_at  unix nanoseconds: the picture is hidden from the Photos timeline only
-- Both belong to the node row, so they follow the file through renames and external moves and go away with the row
-- (trashing, purge). A scan never touches them.
ALTER TABLE nodes ADD COLUMN masked_at INTEGER;
ALTER TABLE nodes ADD COLUMN archived_at INTEGER;
CREATE INDEX nodes_masked ON nodes (masked_at) WHERE masked_at IS NOT NULL;
CREATE INDEX nodes_archived ON nodes (archived_at) WHERE archived_at IS NOT NULL;
-- Files of the same size are the candidates of the first (free) fingerprint step.
CREATE INDEX nodes_file_size ON nodes (size) WHERE kind = 'file';

-- Progressive content fingerprints (PLAN 4.6), keyed by node uuid like media rows. A row is only made for a file whose
-- size is shared with another file; content_hash (full BLAKE3) is only filled in for a file whose quick_hash is
-- shared. size and mtime are those of the file when the row was written: a row that does not match the node any
-- more is stale and ignored (and recomputed), so a changed file can never keep an old fingerprint. Rows of files that
-- are gone are dropped lazily.
CREATE TABLE fingerprints (
    node_uuid    TEXT PRIMARY KEY,
    size         INTEGER NOT NULL,
    mtime        INTEGER NOT NULL,          -- unix nanoseconds
    quick_hash   TEXT NOT NULL,             -- xxh3 of the first and last 64 KiB and of the size, hex
    content_hash TEXT,                      -- BLAKE3 of the whole file, hex, NULL until needed
    updated_at   INTEGER NOT NULL
);
CREATE INDEX fingerprints_quick ON fingerprints (size, quick_hash);

-- +goose Down
DROP INDEX fingerprints_quick;
DROP TABLE fingerprints;
DROP INDEX nodes_file_size;
DROP INDEX nodes_archived;
DROP INDEX nodes_masked;
ALTER TABLE nodes DROP COLUMN archived_at;
ALTER TABLE nodes DROP COLUMN masked_at;
