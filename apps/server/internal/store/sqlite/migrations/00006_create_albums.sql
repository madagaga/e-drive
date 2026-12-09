-- +goose Up
-- Virtual albums (PLAN 8.3): a named, ordered selection of media from any space. Items point at files by
-- (space_id, node_uuid), without a foreign key to the per-space databases: an item whose file is gone is
-- simply hidden when the album is read. Deleting an album deletes its items, never a file.
CREATE TABLE albums (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    cover_space_id  TEXT,
    cover_node_uuid TEXT,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);
CREATE TABLE album_items (
    album_id  TEXT NOT NULL REFERENCES albums (id) ON DELETE CASCADE,
    space_id  TEXT NOT NULL,
    node_uuid TEXT NOT NULL,
    position  INTEGER NOT NULL,
    added_at  TEXT NOT NULL,
    PRIMARY KEY (album_id, space_id, node_uuid)
);
CREATE INDEX album_items_order ON album_items (album_id, position);
CREATE INDEX album_items_node ON album_items (space_id, node_uuid);

-- +goose Down
DROP TABLE album_items;
DROP TABLE albums;