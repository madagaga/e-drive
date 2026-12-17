-- +goose Up
-- Lets the upload pre-check of the mobile app ask which content hashes are already stored.
CREATE INDEX fingerprints_content ON fingerprints (content_hash) WHERE content_hash IS NOT NULL;

-- +goose Down
DROP INDEX fingerprints_content;
