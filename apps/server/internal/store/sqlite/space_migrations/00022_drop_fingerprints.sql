-- +goose Up
-- The duplicates feature groups the files by the content hash of content_hashes (every live file has one), so the
-- progressive fingerprints (size, quick hash, then content hash for the files that collide) are not needed any more.
-- The full hashes already computed are kept: they are the same BLAKE3 values.
INSERT OR IGNORE INTO content_hashes (node_uuid, size, mtime, hash)
SELECT node_uuid, size, mtime, unhex(content_hash) FROM fingerprints
WHERE content_hash IS NOT NULL AND length(content_hash) = 64 AND unhex(content_hash) IS NOT NULL;
DROP INDEX fingerprints_quick;
DROP TABLE fingerprints;

-- +goose Down
CREATE TABLE fingerprints (
    node_uuid    TEXT PRIMARY KEY,
    size         INTEGER NOT NULL,
    mtime        INTEGER NOT NULL,          -- unix nanoseconds
    quick_hash   TEXT NOT NULL,             -- xxh3 of the first and last 64 KiB and of the size, hex
    content_hash TEXT,                      -- BLAKE3 of the whole file, hex, NULL until needed
    updated_at   INTEGER NOT NULL
);
CREATE INDEX fingerprints_quick ON fingerprints (size, quick_hash);
