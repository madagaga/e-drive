-- +goose Up
-- The in-app notification center. Timestamps use the fixed-width UTC layout of the audit log, so that comparing
-- the strings orders the times. dedup_key collapses repeats: while a notification with a key is unread, notifying
-- again with the same key updates that row instead of inserting another one.
CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    kind       TEXT NOT NULL,
    severity   TEXT NOT NULL CHECK (severity IN ('info', 'warning', 'error')),
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    link       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    read_at    TEXT,
    dedup_key  TEXT
);

CREATE INDEX notifications_created ON notifications (created_at, id);
CREATE UNIQUE INDEX notifications_unread_dedup ON notifications (dedup_key) WHERE dedup_key IS NOT NULL AND read_at IS NULL;

-- +goose Down
DROP TABLE notifications;
