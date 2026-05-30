CREATE TABLE return_addresses (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    address_lines JSONB NOT NULL,
    country TEXT NOT NULL DEFAULT 'US',
    address_validation_id TEXT REFERENCES address_validations(id),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX return_addresses_validation_idx
ON return_addresses(address_validation_id)
WHERE address_validation_id IS NOT NULL;
