CREATE TABLE payment_intents (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    letter_id TEXT NOT NULL REFERENCES letters(id) ON DELETE CASCADE,
    rendered_artifact_id TEXT NOT NULL REFERENCES rendered_artifacts(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    provider TEXT NOT NULL,
    provider_intent_id TEXT NOT NULL,
    status TEXT NOT NULL,
    currency TEXT NOT NULL,
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
    artifact_hash TEXT NOT NULL,
    page_count INTEGER NOT NULL CHECK (page_count > 0),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    UNIQUE (user_id, idempotency_key),
    UNIQUE (provider, provider_intent_id)
);

CREATE INDEX payment_intents_user_id_created_at_idx ON payment_intents(user_id, created_at DESC);
CREATE INDEX payment_intents_letter_id_idx ON payment_intents(letter_id);
CREATE INDEX payment_intents_artifact_id_idx ON payment_intents(rendered_artifact_id);
CREATE INDEX payment_intents_status_idx ON payment_intents(status);
