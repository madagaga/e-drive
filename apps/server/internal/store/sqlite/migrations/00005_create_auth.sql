-- +goose Up
-- The instance has exactly one account (id is pinned to 1).
CREATE TABLE account (
    id             INTEGER PRIMARY KEY CHECK (id = 1),
    password_hash  TEXT NOT NULL,
    totp_secret    TEXT NOT NULL,
    totp_last_step INTEGER NOT NULL DEFAULT 0,
    created_at     TEXT NOT NULL
);

CREATE TABLE recovery_codes (
    code_hash TEXT PRIMARY KEY, -- hex SHA-256 of the normalized code
    used_at   INTEGER           -- unix seconds, NULL while unused
);

-- Times are unix seconds. id is the hex SHA-256 of the session token.
CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL,
    user_agent   TEXT NOT NULL DEFAULT '',
    ip           TEXT NOT NULL DEFAULT '',
    label        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX sessions_expires_at ON sessions (expires_at);

-- +goose Down
DROP TABLE sessions;
DROP TABLE recovery_codes;
DROP TABLE account;
