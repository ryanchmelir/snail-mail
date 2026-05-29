CREATE TABLE payment_events (
    id TEXT PRIMARY KEY,
    payment_intent_id TEXT NOT NULL REFERENCES payment_intents(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_event_id TEXT NOT NULL,
    provider_intent_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    status TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (provider, provider_event_id)
);

CREATE INDEX payment_events_payment_intent_id_created_at_idx ON payment_events(payment_intent_id, created_at ASC);
CREATE INDEX payment_events_user_id_created_at_idx ON payment_events(user_id, created_at DESC);
