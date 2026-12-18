-- +goose Up
-- The BLAKE3 hash (32 bytes) of the whole content of every live file, for the upload pre-check of the mobile app and
-- to spare the duplicates feature its own full hashing. Keyed by node uuid like the other derived data; size and mtime
-- are those of the file when it was hashed, so a row that does not match the node any more is stale (the file
-- changed) and is ignored and recomputed. Rows of files that are gone are dropped lazily.
CREATE TABLE content_hashes (
    node_uuid TEXT PRIMARY KEY,
    size      INTEGER NOT NULL,
    mtime     INTEGER NOT NULL,                     -- unix nanoseconds
    hash      BLOB NOT NULL CHECK (length(hash) = 32)
);
CREATE INDEX content_hashes_hash ON content_hashes (hash);

-- Replaced by the table above (the fingerprints only cover files that share a size with another file).
DROP INDEX fingerprints_content;

-- +goose Down
CREATE INDEX fingerprints_content ON fingerprints (content_hash) WHERE content_hash IS NOT NULL;
DROP INDEX content_hashes_hash;
DROP TABLE content_hashes;
