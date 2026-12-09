-- +goose Up
ALTER TABLE spaces ADD COLUMN scan_interval INTEGER NOT NULL DEFAULT 86400; -- seconds, 0 = periodic scan disabled
ALTER TABLE spaces ADD COLUMN fs_id TEXT NOT NULL DEFAULT '';               -- filesystem identity of the root

-- +goose Down
ALTER TABLE spaces DROP COLUMN fs_id;
ALTER TABLE spaces DROP COLUMN scan_interval;