CREATE TABLE address_validations (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL,
    input_name TEXT NOT NULL,
    input_address_lines JSONB NOT NULL,
    normalized_name TEXT NOT NULL DEFAULT '',
    normalized_address_lines JSONB NOT NULL DEFAULT '[]'::jsonb,
    country TEXT NOT NULL DEFAULT 'US',
    status TEXT NOT NULL,
    deliverability TEXT NOT NULL DEFAULT '',
    correction_required TEXT NOT NULL,
    approved BOOLEAN NOT NULL DEFAULT FALSE,
    provider TEXT NOT NULL,
    provider_reference_id TEXT NOT NULL DEFAULT '',
    provider_raw_status TEXT NOT NULL DEFAULT '',
    confidence_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    approved_at TIMESTAMPTZ
);

CREATE INDEX address_validations_user_purpose_created_idx
ON address_validations(user_id, purpose, created_at DESC);

CREATE INDEX address_validations_provider_reference_idx
ON address_validations(provider, provider_reference_id)
WHERE provider_reference_id <> '';

CREATE INDEX address_validations_status_idx ON address_validations(status);
