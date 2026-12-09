-- +goose Up
-- Favourites are keyed by node uuid, which survives renames and moves (a node keeps its uuid).
-- A favourite is dropped as soon as its node row is deleted: a purge by a full scan, but also
-- trashing (the rows of a trashed subtree are deleted), so a restored item is not a favourite
-- any more. Tombstoned nodes keep their row (a scan may revive them) but are hidden from listings.
CREATE TABLE favorites (
    node_uuid  TEXT PRIMARY KEY,
    created_at TEXT NOT NULL
);

-- +goose StatementBegin
CREATE TRIGGER nodes_favorites_ad AFTER DELETE ON nodes BEGIN
    DELETE FROM favorites WHERE node_uuid = old.uuid;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER nodes_favorites_ad;
DROP TABLE favorites;
