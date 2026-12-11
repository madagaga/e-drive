-- +goose Up
-- Change log of the nodes, read by the federation "changes" feed. It only records once change_log.enabled is 1
-- (turned on when the first share of the space is claimed), so a space nobody shares pays nothing for it.
CREATE TABLE change_log (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    enabled     INTEGER NOT NULL DEFAULT 0,
    pruned_upto INTEGER NOT NULL DEFAULT 0
);
INSERT INTO change_log (id) VALUES (1);

CREATE TABLE node_changes (
    seq         INTEGER PRIMARY KEY AUTOINCREMENT,
    node_uuid   TEXT NOT NULL,
    kind        TEXT NOT NULL,
    name        TEXT NOT NULL,
    old_name    TEXT NOT NULL DEFAULT '',
    parent_uuid TEXT NOT NULL DEFAULT '',
    old_parent  TEXT NOT NULL DEFAULT '',
    op          TEXT NOT NULL CHECK (op IN ('put', 'delete')),
    at          INTEGER NOT NULL -- unix nanoseconds
);

-- +goose StatementBegin
CREATE TRIGGER node_changes_insert AFTER INSERT ON nodes
WHEN NEW.parent_id IS NOT NULL AND (SELECT enabled FROM change_log) = 1
BEGIN
    INSERT INTO node_changes (node_uuid, kind, name, parent_uuid, op, at)
    VALUES (NEW.uuid, NEW.kind, NEW.name, COALESCE((SELECT uuid FROM nodes WHERE id = NEW.parent_id), ''), 'put',
            CAST(strftime('%s', 'now') AS INTEGER) * 1000000000);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER node_changes_update AFTER UPDATE ON nodes
WHEN NEW.parent_id IS NOT NULL AND (SELECT enabled FROM change_log) = 1
 AND (OLD.parent_id IS NOT NEW.parent_id OR OLD.name <> NEW.name OR OLD.size <> NEW.size OR OLD.mtime <> NEW.mtime
      OR OLD.content_hash IS NOT NEW.content_hash OR OLD.missing_since IS NOT NEW.missing_since)
BEGIN
    INSERT INTO node_changes (node_uuid, kind, name, old_name, parent_uuid, old_parent, op, at)
    VALUES (NEW.uuid, NEW.kind, NEW.name, OLD.name,
            COALESCE((SELECT uuid FROM nodes WHERE id = NEW.parent_id), ''),
            COALESCE((SELECT uuid FROM nodes WHERE id = OLD.parent_id), ''),
            CASE WHEN NEW.missing_since IS NOT NULL THEN 'delete' ELSE 'put' END,
            CAST(strftime('%s', 'now') AS INTEGER) * 1000000000);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER node_changes_delete AFTER DELETE ON nodes
WHEN OLD.parent_id IS NOT NULL AND (SELECT enabled FROM change_log) = 1
BEGIN
    INSERT INTO node_changes (node_uuid, kind, name, parent_uuid, op, at)
    VALUES (OLD.uuid, OLD.kind, OLD.name, COALESCE((SELECT uuid FROM nodes WHERE id = OLD.parent_id), ''), 'delete',
            CAST(strftime('%s', 'now') AS INTEGER) * 1000000000);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER node_changes_delete;
DROP TRIGGER node_changes_update;
DROP TRIGGER node_changes_insert;
DROP TABLE node_changes;
DROP TABLE change_log;
