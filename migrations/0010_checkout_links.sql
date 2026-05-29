CREATE TABLE checkout_links (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    payment_intent_id TEXT NOT NULL REFERENCES payment_intents(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_checkout_session_id TEXT NOT NULL,
    token_hash TEXT NOT NULL,
    token_nonce TEXT NOT NULL,
    status TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    first_visited_at TIMESTAMPTZ,
    last_visited_at TIMESTAMPTZ,
    visit_count INTEGER NOT NULL DEFAULT 0 CHECK (visit_count >= 0),
    UNIQUE (payment_intent_id),
    UNIQUE (token_hash)
);

CREATE UNIQUE INDEX checkout_links_provider_session_idx
ON checkout_links(provider, provider_checkout_session_id);

CREATE INDEX checkout_links_user_id_created_at_idx ON checkout_links(user_id, created_at DESC);
CREATE INDEX checkout_links_status_expires_at_idx ON checkout_links(status, expires_at);
