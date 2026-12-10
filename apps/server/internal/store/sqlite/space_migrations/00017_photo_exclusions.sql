-- +goose Up
-- Folders (and the root of the space, which stands for the whole space) that the owner left out of Photos
-- ("Do not include in Photos"), keyed by node uuid like favourites: the mark follows a folder through renames
-- and moves, and covers everything below it. It is dropped with the node row. Nothing is written to the space.
CREATE TABLE photo_exclusions (
    node_uuid  TEXT PRIMARY KEY,
    created_at INTEGER NOT NULL             -- unix nanoseconds
);

-- +goose StatementBegin
CREATE TRIGGER nodes_photo_exclusions_ad AFTER DELETE ON nodes BEGIN
    DELETE FROM photo_exclusions WHERE node_uuid = old.uuid;
END;
-- +goose StatementEnd

-- The GC of the thumbnail cache asks which content keys are still in use.
CREATE INDEX media_content_key ON media (content_key) WHERE content_key IS NOT NULL;

-- Filters of the timeline: kind and camera narrow the walk of media_timeline.
CREATE INDEX media_kind_timeline ON media (kind, taken_at DESC, node_uuid) WHERE taken_at IS NOT NULL;

-- +goose Down
DROP INDEX media_kind_timeline;
DROP INDEX media_content_key;
DROP TRIGGER nodes_photo_exclusions_ad;
DROP TABLE photo_exclusions;
