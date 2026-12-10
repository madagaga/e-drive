-- +goose Up
-- A stable message code and its parameters (a JSON object of strings and numbers), so that a client can translate
-- the notification. title and body stay the English fallback. Rows written before this migration keep code ''.
ALTER TABLE notifications ADD COLUMN code TEXT NOT NULL DEFAULT '';
ALTER TABLE notifications ADD COLUMN params TEXT NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE notifications DROP COLUMN params;
ALTER TABLE notifications DROP COLUMN code;
