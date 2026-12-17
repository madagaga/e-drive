-- +goose Up
-- Walk of the files by modification time, newest first (browse by kind, recently changed): a page reads this index
-- from the cursor and stops after its limit, whatever the number of files.
CREATE INDEX nodes_file_mtime ON nodes (mtime DESC, id DESC) WHERE kind = 'file' AND missing_since IS NULL;

-- The views that leave out hidden folders (Photos, browse) start from the folders: with this index they read the folders
-- only instead of every node.
CREATE INDEX nodes_folders ON nodes (parent_id) WHERE kind = 'folder';

-- +goose Down
DROP INDEX nodes_folders;
DROP INDEX nodes_file_mtime;