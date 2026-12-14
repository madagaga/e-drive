-- +goose Up
-- The topmost folder that an apply created ("" when the destination already existed): undoing the run removes the
-- folders it created, as long as they are empty.
ALTER TABLE album_applies ADD COLUMN created_path TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE album_applies DROP COLUMN created_path;
