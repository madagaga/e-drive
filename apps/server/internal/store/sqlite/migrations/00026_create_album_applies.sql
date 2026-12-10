-- +goose Up
-- Runs of "apply a virtual album" (turn the album into a real folder). The id is also the batch id
-- of the moves in the move journal of the space, which makes the run undoable. The album stays as it
-- is; the row remembers the folder it was applied to.
CREATE TABLE album_applies (
    id          TEXT PRIMARY KEY,
    album_id    TEXT NOT NULL REFERENCES albums (id) ON DELETE CASCADE,
    space_id    TEXT NOT NULL,
    dest_uuid   TEXT NOT NULL,              -- uuid of the destination folder (survives renames)
    dest_path   TEXT NOT NULL,              -- its path when applied
    applied_at  TEXT NOT NULL,
    moved       INTEGER NOT NULL,
    skipped     INTEGER NOT NULL,
    failed      INTEGER NOT NULL,
    undone_at   TEXT
);
CREATE INDEX album_applies_album ON album_applies (album_id, applied_at);

-- +goose Down
DROP TABLE album_applies;
