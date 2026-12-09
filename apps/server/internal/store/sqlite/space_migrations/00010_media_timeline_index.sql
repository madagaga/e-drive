-- +goose Up
-- Timeline order of the Photos view: capture time descending, then node uuid. It replaces media_taken,
-- which it covers. Only processed rows have a capture time.
DROP INDEX media_taken;
CREATE INDEX media_timeline ON media (taken_at DESC, node_uuid) WHERE taken_at IS NOT NULL;

-- +goose Down
DROP INDEX media_timeline;
CREATE INDEX media_taken ON media (taken_at);
