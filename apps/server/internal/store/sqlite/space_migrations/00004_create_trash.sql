-- +goose Up
-- Trash records. The data itself lives outside the space, in the instance state directory
-- (spaces-data/<space-id>/trash/<id>/<name>); the node rows of a trashed subtree are deleted.
CREATE TABLE trash (
    id            TEXT PRIMARY KEY,         -- uuid of the trash entry
    node_id       TEXT NOT NULL,            -- uuid the root node had (kept for restore)
    original_path TEXT NOT NULL,            -- logical path in the space, without leading slash
    name          TEXT NOT NULL,
    is_dir        INTEGER NOT NULL CHECK (is_dir IN (0, 1)),
    size          INTEGER NOT NULL DEFAULT 0,
    trashed_at    INTEGER NOT NULL,         -- unix nanoseconds
    purge_after   INTEGER NOT NULL          -- unix nanoseconds
);
CREATE INDEX trash_purge_after ON trash (purge_after);

-- +goose Down
DROP TABLE trash;
