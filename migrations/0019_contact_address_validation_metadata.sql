ALTER TABLE contacts
ADD COLUMN address_validation_id TEXT REFERENCES address_validations(id) ON DELETE SET NULL,
ADD COLUMN address_validation_checked_at TIMESTAMPTZ,
ADD COLUMN address_validation_fingerprint TEXT NOT NULL DEFAULT '';

CREATE INDEX contacts_address_validation_id_idx
ON contacts(address_validation_id)
WHERE address_validation_id IS NOT NULL;
