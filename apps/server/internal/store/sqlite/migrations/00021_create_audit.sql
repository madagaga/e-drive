-- +goose Up
-- Append-only audit log (PLAN 7.7). `at` is RFC3339 UTC with a fixed width (milliseconds), so that string
-- comparison orders it. Retention is applied by the server (purge of old rows).
CREATE TABLE audit_log (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    at        TEXT NOT NULL,
    actor     TEXT NOT NULL,
    ip        TEXT NOT NULL DEFAULT '',
    action    TEXT NOT NULL,
    space_id  TEXT NOT NULL DEFAULT '',
    node_uuid TEXT NOT NULL DEFAULT '',
    path      TEXT NOT NULL DEFAULT '',
    details   TEXT NOT NULL DEFAULT '{}',
    result    TEXT NOT NULL
);
CREATE INDEX audit_log_at ON audit_log (at);
CREATE INDEX audit_log_action ON audit_log (action, id);

-- +goose Down
DROP TABLE audit_log;
