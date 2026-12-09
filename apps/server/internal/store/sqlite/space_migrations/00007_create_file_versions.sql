-- +goose Up
-- Previous contents of files replaced through e-drive. The blobs live outside the space, in the
-- instance state directory (spaces-data/<space-id>/<storage_path>). Versions are keyed by the node
-- uuid, which survives renames, moves and trashing (a trashed file keeps its versions until it is
-- purged from the trash). There is deliberately no foreign key to nodes: the node rows of a
-- trashed subtree are deleted.
CREATE TABLE file_versions (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    node_uuid    TEXT NOT NULL,
    version_no   INTEGER NOT NULL,
    size         INTEGER NOT NULL,
    mtime        INTEGER NOT NULL,          -- unix nanoseconds, modification time of the content
    content_hash TEXT,                      -- NULL when unknown
    created_at   INTEGER NOT NULL,          -- unix nanoseconds, when the version was archived
    storage_path TEXT NOT NULL,             -- relative to spaces-data/<space-id>, slash-separated
    UNIQUE (node_uuid, version_no)
);
CREATE INDEX file_versions_created_at ON file_versions (created_at);

-- +goose Down
DROP TABLE file_versions;
