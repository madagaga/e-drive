-- +goose Up
-- Second index on the node names, by groups of three characters: finds a text anywhere in a name ("annuel" in
-- "MonRapportAnnuel.xlsx"), which nodes_fts (whole words and their beginnings) cannot do. External content: the names
-- are read from nodes, not stored twice, so the triggers must give the old name to take a row out.
CREATE VIRTUAL TABLE nodes_tri USING fts5(
    name,
    content = 'nodes',
    content_rowid = 'id',
    tokenize = 'trigram remove_diacritics 1'
);

INSERT INTO nodes_tri (rowid, name) SELECT id, name FROM nodes WHERE parent_id IS NOT NULL;

-- +goose StatementBegin
CREATE TRIGGER nodes_tri_ai AFTER INSERT ON nodes WHEN new.parent_id IS NOT NULL BEGIN
    INSERT INTO nodes_tri (rowid, name) VALUES (new.id, new.name);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER nodes_tri_au AFTER UPDATE OF name ON nodes WHEN new.parent_id IS NOT NULL AND new.name <> old.name BEGIN
    INSERT INTO nodes_tri (nodes_tri, rowid, name) VALUES ('delete', old.id, old.name);
    INSERT INTO nodes_tri (rowid, name) VALUES (new.id, new.name);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER nodes_tri_ad AFTER DELETE ON nodes WHEN old.parent_id IS NOT NULL BEGIN
    INSERT INTO nodes_tri (nodes_tri, rowid, name) VALUES ('delete', old.id, old.name);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER nodes_tri_ad;
DROP TRIGGER nodes_tri_au;
DROP TRIGGER nodes_tri_ai;
DROP TABLE nodes_tri;
