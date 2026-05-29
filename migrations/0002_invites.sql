CREATE TABLE invites (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    claimed_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    claimed_fingerprint TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    claimed_at TIMESTAMPTZ
);

CREATE INDEX invites_claimed_at_idx ON invites(claimed_at);

