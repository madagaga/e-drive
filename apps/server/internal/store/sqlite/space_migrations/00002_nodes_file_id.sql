-- +goose Up
ALTER TABLE nodes ADD COLUMN file_id TEXT;    -- stable identity on the filesystem (inode, file index); NULL when unknown
ALTER TABLE nodes ADD COLUMN quick_hash TEXT; -- fallback for move detection when file_id is unavailable

-- +goose Down
ALTER TABLE nodes DROP COLUMN quick_hash;
ALTER TABLE nodes DROP COLUMN file_id;