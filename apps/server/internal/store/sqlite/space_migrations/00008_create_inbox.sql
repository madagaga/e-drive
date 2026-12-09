-- +goose Up
-- Journal of the moves made through e-drive (files only). from_parent and to_parent are the uuids of
-- the folders (the uuid of the root node for the root), which survive renames and moves of folders.
-- The journal feeds the suggestions of the inbox; undone inbox moves are removed from it.
CREATE TABLE move_events (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    node_uuid   TEXT NOT NULL,
    from_parent TEXT NOT NULL,
    to_parent   TEXT NOT NULL,
    name        TEXT NOT NULL,              -- name of the file after the move
    ext         TEXT NOT NULL,              -- lowercase extension without the dot, '' when none
    origin      TEXT NOT NULL CHECK (origin IN ('manual', 'inbox')),
    created_at  INTEGER NOT NULL            -- unix nanoseconds
);
CREATE INDEX move_events_ext ON move_events (ext, id);

-- Files that landed in the root of the space and wait to be sorted. Keyed by node uuid. There is
-- deliberately no foreign key to nodes (the rows of a trashed subtree are deleted): items whose
-- node is gone, or no longer in the root, are dropped lazily when the inbox is read.
CREATE TABLE inbox_items (
    node_uuid        TEXT PRIMARY KEY,
    added_at         INTEGER NOT NULL,      -- unix nanoseconds
    source           TEXT NOT NULL CHECK (source IN ('upload', 'scan')),
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'dismissed')),
    suggested_parent TEXT,                  -- folder uuid of the destination chosen when accepted
    reason           TEXT,                  -- why that destination was suggested, when it was
    decided_at       INTEGER,               -- unix nanoseconds
    from_parent      TEXT                   -- folder uuid the file was in when it was accepted
);
CREATE INDEX inbox_items_status ON inbox_items (status, added_at);

-- +goose Down
DROP TABLE inbox_items;
DROP TABLE move_events;
