-- +goose Up
-- Sidecar metadata delivered next to a media file (the JSON files of a Google Takeout): capture time, position and
-- description, keyed by node uuid like media rows. They are applied to the media row after the metadata of the file
-- itself (EXIF wins) and before the file time; the file in the space is never modified.
CREATE TABLE media_sidecar (
    node_uuid   TEXT PRIMARY KEY,
    taken_at    INTEGER,                    -- unix nanoseconds
    gps_lat     REAL,
    gps_lon     REAL,
    description TEXT NOT NULL DEFAULT '',
    source      TEXT NOT NULL DEFAULT 'takeout',
    created_at  INTEGER NOT NULL
);

-- +goose Down
DROP TABLE media_sidecar;
