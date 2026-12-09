-- +goose Up
CREATE TABLE spaces (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL UNIQUE,
    driver       TEXT NOT NULL,
    root         TEXT NOT NULL,
    layout       TEXT NOT NULL DEFAULT 'native',
    read_only    INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL DEFAULT 'active',
    db_path      TEXT NOT NULL,
    last_scan_at TEXT,
    created_at   TEXT NOT NULL
);

-- +goose Down
DROP TABLE spaces;
