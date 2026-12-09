-- +goose Up
-- Runtime-editable instance settings (PLAN D44). An environment variable still wins over a stored value.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- Profile of the single account: a display name and when the credentials last changed (unix seconds, NULL = unknown).
ALTER TABLE account ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE account ADD COLUMN password_changed_at INTEGER;
ALTER TABLE account ADD COLUMN totp_enrolled_at INTEGER;
UPDATE account SET password_changed_at = CAST(strftime('%s', created_at) AS INTEGER),
                   totp_enrolled_at = CAST(strftime('%s', created_at) AS INTEGER);

-- +goose Down
ALTER TABLE account DROP COLUMN totp_enrolled_at;
ALTER TABLE account DROP COLUMN password_changed_at;
ALTER TABLE account DROP COLUMN display_name;
DROP TABLE settings;
