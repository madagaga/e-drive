-- +goose Up
-- Public links (PLAN 6.4). A link points at a file or folder by (space_id, node_uuid), without a foreign key
-- to the per-space databases: when the node is trashed or deleted the link simply stops resolving. Only the
-- SHA-256 of the token is stored. max_downloads = 0 means unlimited.
CREATE TABLE links (
    id             TEXT PRIMARY KEY,
    token_hash     TEXT NOT NULL UNIQUE,
    space_id       TEXT NOT NULL,
    node_uuid      TEXT NOT NULL,
    kind           TEXT NOT NULL CHECK (kind IN ('file', 'folder')),
    name           TEXT NOT NULL,
    password_hash  TEXT NOT NULL DEFAULT '',
    expires_at     TEXT NOT NULL,
    max_downloads  INTEGER NOT NULL DEFAULT 0,
    downloads      INTEGER NOT NULL DEFAULT 0,
    allow_download INTEGER NOT NULL DEFAULT 1,
    created_at     TEXT NOT NULL,
    last_access_at TEXT,
    revoked_at     TEXT
);
CREATE INDEX links_node ON links (space_id, node_uuid);

-- +goose Down
DROP TABLE links;
