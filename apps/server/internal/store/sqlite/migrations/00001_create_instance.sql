-- +goose Up
CREATE TABLE instance (
    id         TEXT PRIMARY KEY,
    created_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE instance;
