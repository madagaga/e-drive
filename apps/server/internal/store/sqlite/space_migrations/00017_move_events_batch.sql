-- +goose Up
-- Moves made by "apply a virtual album" are journaled with the origin 'album' and the id of the batch,
-- so that the whole batch can be undone. SQLite cannot alter a CHECK constraint: rebuild the table.
CREATE TABLE move_events_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    node_uuid   TEXT NOT NULL,
    from_parent TEXT NOT NULL,
    to_parent   TEXT NOT NULL,
    name        TEXT NOT NULL,              -- name of the file after the move
    ext         TEXT NOT NULL,              -- lowercase extension without the dot, '' when none
    origin      TEXT NOT NULL CHECK (origin IN ('manual', 'inbox', 'album')),
    created_at  INTEGER NOT NULL,           -- unix nanoseconds
    batch_id    TEXT,                       -- set for the moves of one "apply album" run
    from_name   TEXT                        -- name of the file before the move (a taken name gets a suffix)
);
INSERT INTO move_events_new (id, node_uuid, from_parent, to_parent, name, ext, origin, created_at)
    SELECT id, node_uuid, from_parent, to_parent, name, ext, origin, created_at FROM move_events;
DROP TABLE move_events;
ALTER TABLE move_events_new RENAME TO move_events;
CREATE INDEX move_events_ext ON move_events (ext, id);
CREATE INDEX move_events_batch ON move_events (batch_id) WHERE batch_id IS NOT NULL;

-- +goose Down
DROP INDEX move_events_batch;
