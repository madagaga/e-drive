-- +goose Up
-- Tombstone: set when a scan no longer sees the entry. The node keeps its uuid so a later
-- scan can recognize the entry as moved; only a full scan purges it.
ALTER TABLE nodes ADD COLUMN missing_since INTEGER; -- unix nanoseconds, NULL = present
CREATE INDEX nodes_missing ON nodes (missing_since) WHERE missing_since IS NOT NULL;

-- +goose Down
DROP INDEX nodes_missing;
ALTER TABLE nodes DROP COLUMN missing_since;