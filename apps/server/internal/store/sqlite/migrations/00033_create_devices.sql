-- +goose Up
-- Paired mobile devices. id is random; token_hash is the hex SHA-256 of the device token (the token itself is
-- never stored). Times are unix seconds.
CREATE TABLE devices (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    platform     TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    revoked_at   INTEGER                 -- NULL while the device is active
);

-- Pairing attempts shown as a QR code. code_hash and poll_hash are hex SHA-256 values. The state goes
-- pending -> claimed (a phone scanned the code) -> approved or denied (the owner decided); expired is derived from
-- expires_at. device_id is set when the approved phone collected its token (once).
CREATE TABLE device_pairings (
    id              TEXT PRIMARY KEY,
    code_hash       TEXT NOT NULL UNIQUE,
    created_at      INTEGER NOT NULL,
    expires_at      INTEGER NOT NULL,
    state           TEXT NOT NULL CHECK (state IN ('pending', 'claimed', 'approved', 'denied', 'expired')),
    device_name     TEXT NOT NULL DEFAULT '',
    device_platform TEXT NOT NULL DEFAULT '',
    poll_hash       TEXT NOT NULL DEFAULT '',
    device_id       TEXT
);
CREATE INDEX device_pairings_poll ON device_pairings (poll_hash) WHERE poll_hash <> '';
CREATE INDEX device_pairings_expires ON device_pairings (expires_at);

-- +goose Down
DROP INDEX device_pairings_expires;
DROP INDEX device_pairings_poll;
DROP TABLE device_pairings;
DROP TABLE devices;
