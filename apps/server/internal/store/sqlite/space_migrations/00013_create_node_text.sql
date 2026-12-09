-- +goose Up
-- Text extracted from the documents of the space (PDF, Office/ODF, plain text), keyed by node uuid
-- like media rows: a row follows the file through renames and moves, has deliberately no foreign
-- key to nodes and is dropped lazily by the text sync once its node is gone. status = 'pending'
-- means "to be extracted". file_size and file_mtime are those of the file when the row was
-- refreshed; a different size or mtime in the index makes the row stale.
CREATE TABLE node_text (
    node_uuid  TEXT PRIMARY KEY,
    source     TEXT NOT NULL CHECK (source IN ('pdf', 'office', 'plain')),
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'done', 'failed', 'unsupported', 'empty')),
    error      TEXT,
    text       TEXT NOT NULL DEFAULT '',
    chars      INTEGER NOT NULL DEFAULT 0,
    file_size  INTEGER NOT NULL,
    file_mtime INTEGER NOT NULL,            -- unix nanoseconds
    updated_at INTEGER NOT NULL             -- unix nanoseconds
);
CREATE INDEX node_text_status ON node_text (status);

-- Full-text index on the text, with the tokenizer of the name index. External content: the text is
-- stored once, in node_text, and the index only holds the terms (snippet() reads the text from
-- node_text). rowid = node_text.rowid, which stays put when a row is updated in place (the sync
-- uses UPSERT, never REPLACE). Only the 3-character prefix is indexed, to keep the index small.
CREATE VIRTUAL TABLE node_fts USING fts5(
    text,
    content = 'node_text',
    content_rowid = 'rowid',
    tokenize = 'unicode61 remove_diacritics 2',
    prefix = '3'
);

-- +goose StatementBegin
CREATE TRIGGER node_text_ai AFTER INSERT ON node_text WHEN new.text <> '' BEGIN
    INSERT INTO node_fts (rowid, text) VALUES (new.rowid, new.text);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER node_text_ad AFTER DELETE ON node_text WHEN old.text <> '' BEGIN
    INSERT INTO node_fts (node_fts, rowid, text) VALUES ('delete', old.rowid, old.text);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER node_text_au_old AFTER UPDATE OF text ON node_text WHEN old.text <> '' AND old.text <> new.text BEGIN
    INSERT INTO node_fts (node_fts, rowid, text) VALUES ('delete', old.rowid, old.text);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER node_text_au_new AFTER UPDATE OF text ON node_text WHEN new.text <> '' AND old.text <> new.text BEGIN
    INSERT INTO node_fts (rowid, text) VALUES (new.rowid, new.text);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER node_text_au_new;
DROP TRIGGER node_text_au_old;
DROP TRIGGER node_text_ad;
DROP TRIGGER node_text_ai;
DROP TABLE node_fts;
DROP TABLE node_text;
