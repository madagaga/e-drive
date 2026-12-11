-- +goose Up
-- Federation V1: sharing between two e-drive instances (D47).

-- Per-link options: another e-drive may claim the link (consuming it) and gets the role. claimed_at/claimed_by
-- are set once an instance consumed it.
ALTER TABLE links ADD COLUMN allow_federation INTEGER NOT NULL DEFAULT 0;
ALTER TABLE links ADD COLUMN role TEXT NOT NULL DEFAULT 'viewer' CHECK (role IN ('viewer', 'editor'));
ALTER TABLE links ADD COLUMN claimed_at TEXT;
ALTER TABLE links ADD COLUMN claimed_by TEXT NOT NULL DEFAULT '';

-- The Ed25519 key pair of this instance (a single row).
CREATE TABLE fed_identity (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    private_key BLOB NOT NULL,
    public_key  BLOB NOT NULL,
    created_at  TEXT NOT NULL
);

-- Other instances, with the key pinned at first contact.
CREATE TABLE fed_peers (
    instance_id   TEXT PRIMARY KEY,
    base_url      TEXT NOT NULL,
    public_key    TEXT NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    first_seen_at TEXT NOT NULL
);

-- Issuer side: what a consumed link gave to a peer.
CREATE TABLE peer_grants (
    id                 TEXT PRIMARY KEY,
    link_id            TEXT NOT NULL,
    peer_id            TEXT NOT NULL REFERENCES fed_peers (instance_id),
    space_id           TEXT NOT NULL,
    node_uuid          TEXT NOT NULL,
    kind               TEXT NOT NULL CHECK (kind IN ('file', 'folder')),
    name               TEXT NOT NULL,
    role               TEXT NOT NULL CHECK (role IN ('viewer', 'editor')),
    expires_at         TEXT,
    created_at         TEXT NOT NULL,
    last_seen_at       TEXT,
    inactive_at        TEXT,
    inactive_notified  INTEGER NOT NULL DEFAULT 0,
    ended_reason       TEXT NOT NULL DEFAULT '' CHECK (ended_reason IN ('', 'revoked', 'released', 'expired')),
    ended_at           TEXT
);
CREATE INDEX peer_grants_link ON peer_grants (link_id);

-- Recipient side: the shares received from other instances ("remote disks", links_in).
CREATE TABLE links_in (
    id          TEXT PRIMARY KEY,
    issuer_id   TEXT NOT NULL REFERENCES fed_peers (instance_id),
    issuer_url  TEXT NOT NULL,
    grant_id    TEXT NOT NULL,
    name        TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('file', 'folder')),
    role        TEXT NOT NULL CHECK (role IN ('viewer', 'editor')),
    state       TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'gone')),
    created_at  TEXT NOT NULL,
    last_ok_at  TEXT,
    last_error  TEXT NOT NULL DEFAULT '',
    UNIQUE (issuer_id, grant_id)
);

-- Releases (DELETE sent to the issuer) that could not be delivered, retried with an increasing delay.
CREATE TABLE fed_outbox (
    id          TEXT PRIMARY KEY,
    issuer_id   TEXT NOT NULL,
    issuer_url  TEXT NOT NULL,
    grant_id    TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    next_try_at TEXT NOT NULL,
    attempts    INTEGER NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE fed_outbox;
DROP TABLE links_in;
DROP TABLE peer_grants;
DROP TABLE fed_peers;
DROP TABLE fed_identity;
ALTER TABLE links DROP COLUMN claimed_by;
ALTER TABLE links DROP COLUMN claimed_at;
ALTER TABLE links DROP COLUMN role;
ALTER TABLE links DROP COLUMN allow_federation;
