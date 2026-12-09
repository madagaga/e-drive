-- +goose Up
-- The capture time of a media row can now come from a sidecar (a Takeout JSON): taken_source accepts 'sidecar'.
-- SQLite cannot change a CHECK constraint in place, so the table is rebuilt with the same columns and indexes.
CREATE TABLE media_new (
    node_uuid     TEXT PRIMARY KEY,
    kind          TEXT NOT NULL CHECK (kind IN ('image', 'video')),
    mime          TEXT NOT NULL,
    file_size     INTEGER NOT NULL,
    file_mtime    INTEGER NOT NULL,
    meta_done     INTEGER NOT NULL DEFAULT 0,
    taken_at      INTEGER,
    taken_source  TEXT CHECK (taken_source IN ('exif', 'sidecar', 'file', 'upload')),
    width         INTEGER,
    height        INTEGER,
    orientation   INTEGER,
    camera_make   TEXT,
    camera_model  TEXT,
    gps_lat       REAL,
    gps_lon       REAL,
    duration_ms   INTEGER,
    thumb_status  TEXT NOT NULL DEFAULT 'pending' CHECK (thumb_status IN ('pending', 'done', 'failed', 'unsupported')),
    thumb_error   TEXT,
    content_key   TEXT,
    origin        TEXT NOT NULL CHECK (origin IN ('upload', 'scan', 'backfill')),
    added_at      INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    rotation      INTEGER NOT NULL DEFAULT 0 CHECK (rotation IN (0, 90, 180, 270)),
    codec         TEXT,
    thumb_preview INTEGER NOT NULL DEFAULT 0,
    phash         INTEGER,
    live_with     TEXT
);
INSERT INTO media_new (node_uuid, kind, mime, file_size, file_mtime, meta_done, taken_at, taken_source, width, height, orientation,
                       camera_make, camera_model, gps_lat, gps_lon, duration_ms, thumb_status, thumb_error, content_key, origin,
                       added_at, updated_at, rotation, codec, thumb_preview, phash, live_with)
SELECT node_uuid, kind, mime, file_size, file_mtime, meta_done, taken_at, taken_source, width, height, orientation,
       camera_make, camera_model, gps_lat, gps_lon, duration_ms, thumb_status, thumb_error, content_key, origin,
       added_at, updated_at, rotation, codec, thumb_preview, phash, live_with
FROM media;
DROP TABLE media;
ALTER TABLE media_new RENAME TO media;
CREATE INDEX media_status ON media (thumb_status, added_at);
CREATE INDEX media_timeline ON media (taken_at DESC, node_uuid) WHERE taken_at IS NOT NULL;
CREATE INDEX media_ph0 ON media (((phash >> 0) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph1 ON media (((phash >> 16) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph2 ON media (((phash >> 32) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph3 ON media (((phash >> 48) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_live ON media (live_with) WHERE live_with IS NOT NULL;

-- +goose Down
UPDATE media SET taken_source = 'file' WHERE taken_source = 'sidecar';
CREATE TABLE media_old (
    node_uuid     TEXT PRIMARY KEY,
    kind          TEXT NOT NULL CHECK (kind IN ('image', 'video')),
    mime          TEXT NOT NULL,
    file_size     INTEGER NOT NULL,
    file_mtime    INTEGER NOT NULL,
    meta_done     INTEGER NOT NULL DEFAULT 0,
    taken_at      INTEGER,
    taken_source  TEXT CHECK (taken_source IN ('exif', 'file', 'upload')),
    width         INTEGER,
    height        INTEGER,
    orientation   INTEGER,
    camera_make   TEXT,
    camera_model  TEXT,
    gps_lat       REAL,
    gps_lon       REAL,
    duration_ms   INTEGER,
    thumb_status  TEXT NOT NULL DEFAULT 'pending' CHECK (thumb_status IN ('pending', 'done', 'failed', 'unsupported')),
    thumb_error   TEXT,
    content_key   TEXT,
    origin        TEXT NOT NULL CHECK (origin IN ('upload', 'scan', 'backfill')),
    added_at      INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    rotation      INTEGER NOT NULL DEFAULT 0 CHECK (rotation IN (0, 90, 180, 270)),
    codec         TEXT,
    thumb_preview INTEGER NOT NULL DEFAULT 0,
    phash         INTEGER,
    live_with     TEXT
);
INSERT INTO media_old SELECT node_uuid, kind, mime, file_size, file_mtime, meta_done, taken_at, taken_source, width, height, orientation,
                       camera_make, camera_model, gps_lat, gps_lon, duration_ms, thumb_status, thumb_error, content_key, origin,
                       added_at, updated_at, rotation, codec, thumb_preview, phash, live_with FROM media;
DROP TABLE media;
ALTER TABLE media_old RENAME TO media;
CREATE INDEX media_status ON media (thumb_status, added_at);
CREATE INDEX media_timeline ON media (taken_at DESC, node_uuid) WHERE taken_at IS NOT NULL;
CREATE INDEX media_ph0 ON media (((phash >> 0) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph1 ON media (((phash >> 16) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph2 ON media (((phash >> 32) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_ph3 ON media (((phash >> 48) & 65535)) WHERE phash IS NOT NULL;
CREATE INDEX media_live ON media (live_with) WHERE live_with IS NOT NULL;
