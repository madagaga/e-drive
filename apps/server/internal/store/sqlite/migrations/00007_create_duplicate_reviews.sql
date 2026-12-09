-- +goose Up
-- "Keep all, don't remind me" (PLAN 4.6): a reviewed group is remembered as the set of files it had. Files are named
-- by (space_id, node_uuid), like album items, without a foreign key to the per-space databases. A group of the same
-- kind whose members are all in a review stays hidden; it comes back as soon as a file that was not reviewed joins it.
CREATE TABLE duplicate_reviews (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    kind       TEXT NOT NULL CHECK (kind IN ('exact', 'similar')),
    created_at TEXT NOT NULL
);
CREATE TABLE duplicate_review_members (
    review_id INTEGER NOT NULL REFERENCES duplicate_reviews (id) ON DELETE CASCADE,
    space_id  TEXT NOT NULL,
    node_uuid TEXT NOT NULL,
    PRIMARY KEY (review_id, space_id, node_uuid)
);
CREATE INDEX duplicate_review_members_node ON duplicate_review_members (space_id, node_uuid);

-- +goose Down
DROP TABLE duplicate_review_members;
DROP TABLE duplicate_reviews;
