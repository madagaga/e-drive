-- +goose Up
-- Metadata and thumbnail state of the images and videos of the space, keyed by node uuid (like
-- favourites and versions, a row follows the file through renames and moves). There is deliberately
-- no foreign key to nodes: rows whose node is gone are dropped lazily by the media sync. A row is
-- also the unit of work of the thumbnail queue: thumb_status = 'pending' means "to be processed".
CREATE TABLE media (
    node_uuid    TEXT PRIMARY KEY,
    kind         TEXT NOT NULL CHECK (kind IN ('image', 'video')),
    mime         TEXT NOT NULL,
    file_size    INTEGER NOT NULL,          -- size of the file when the row was refreshed
    file_mtime   INTEGER NOT NULL,          -- mtime (unix nanoseconds) of the file when the row was refreshed
    meta_done    INTEGER NOT NULL DEFAULT 0,
    taken_at     INTEGER,                   -- unix nanoseconds
    taken_source TEXT CHECK (taken_source IN ('exif', 'file', 'upload')),
    width        INTEGER,                   -- displayed size, orientation applied
    height       INTEGER,
    orientation  INTEGER,                   -- EXIF orientation 1-8
    camera_make  TEXT,
    camera_model TEXT,
    gps_lat      REAL,
    gps_lon      REAL,
    duration_ms  INTEGER,
    thumb_status TEXT NOT NULL DEFAULT 'pending' CHECK (thumb_status IN ('pending', 'done', 'failed', 'unsupported')),
    thumb_error  TEXT,
    content_key  TEXT,                      -- key of the cached derivatives (see package media)
    origin       TEXT NOT NULL CHECK (origin IN ('upload', 'scan', 'backfill')),
    added_at     INTEGER NOT NULL,          -- unix nanoseconds
    updated_at   INTEGER NOT NULL
);
CREATE INDEX media_status ON media (thumb_status, added_at);
CREATE INDEX media_taken ON media (taken_at);

-- +goose Down
DROP TABLE media;
