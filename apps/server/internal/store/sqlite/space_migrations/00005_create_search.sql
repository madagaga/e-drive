-- +goose Up
-- Full-text index on node names. rowid = nodes.id. unicode61 splits names on every
-- non-alphanumeric character (so "my_file-v2.final.pdf" yields my, file, v2, final, pdf)
-- and folds diacritics; prefix indexes make "rep" -> "Report.pdf" cheap.
-- Kept in sync by triggers on nodes, so every write path (scan batches, moves, replacements,
-- tombstone revival, cascading deletes) is covered. Tombstoned nodes stay in the index and are
-- filtered at query time (missing_since), so reviving one needs no work.
CREATE VIRTUAL TABLE nodes_fts USING fts5(
    name,
    tokenize = 'unicode61 remove_diacritics 2',
    prefix = '2 3'
);

INSERT INTO nodes_fts (rowid, name) SELECT id, name FROM nodes WHERE parent_id IS NOT NULL;

-- +goose StatementBegin
CREATE TRIGGER nodes_fts_ai AFTER INSERT ON nodes WHEN new.parent_id IS NOT NULL BEGIN
    INSERT INTO nodes_fts (rowid, name) VALUES (new.id, new.name);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER nodes_fts_au AFTER UPDATE OF name ON nodes WHEN new.parent_id IS NOT NULL AND new.name <> old.name BEGIN
    UPDATE nodes_fts SET name = new.name WHERE rowid = old.id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER nodes_fts_ad AFTER DELETE ON nodes BEGIN
    DELETE FROM nodes_fts WHERE rowid = old.id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER nodes_fts_ad;
DROP TRIGGER nodes_fts_au;
DROP TRIGGER nodes_fts_ai;
DROP TABLE nodes_fts;
