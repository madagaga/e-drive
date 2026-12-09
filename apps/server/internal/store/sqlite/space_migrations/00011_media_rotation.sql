-- +goose Up
-- The user's rotation of a picture (degrees clockwise: 0, 90, 180 or 270), the only edit of V1. It is
-- stored here, never in the file, and applied to the derivatives and to the reported size. It survives a
-- change of the file (the row is reset by SyncMedia, this column is not).
ALTER TABLE media ADD COLUMN rotation INTEGER NOT NULL DEFAULT 0 CHECK (rotation IN (0, 90, 180, 270));

-- +goose Down
ALTER TABLE media DROP COLUMN rotation;