ALTER TABLE address_validations
ADD COLUMN evidence_version TEXT NOT NULL DEFAULT '',
ADD COLUMN provider_evidence_json JSONB NOT NULL DEFAULT '{}'::jsonb,
ADD COLUMN evidence_hash TEXT NOT NULL DEFAULT '',
ADD COLUMN decision_outcome TEXT NOT NULL DEFAULT '',
ADD COLUMN correction_class TEXT NOT NULL DEFAULT '',
ADD COLUMN decision_reasons_json JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE address_validation_approvals (
    id TEXT PRIMARY KEY,
    validation_id TEXT NOT NULL REFERENCES address_validations(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL,
    decision_outcome TEXT NOT NULL,
    correction_class TEXT NOT NULL,
    approval_kind TEXT NOT NULL,
    selected_name TEXT NOT NULL,
    selected_address_lines JSONB NOT NULL,
    selected_country TEXT NOT NULL DEFAULT 'US',
    selected_address_fingerprint TEXT NOT NULL,
    selected_address_source TEXT NOT NULL,
    reason_codes_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    evidence_version TEXT NOT NULL DEFAULT '',
    evidence_hash TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (validation_id)
);

CREATE INDEX address_validation_approvals_user_purpose_created_idx
ON address_validation_approvals(user_id, purpose, created_at DESC);

CREATE INDEX address_validation_approvals_selected_fingerprint_idx
ON address_validation_approvals(user_id, purpose, selected_address_fingerprint);

ALTER TABLE contacts
ADD COLUMN address_validation_approval_id TEXT REFERENCES address_validation_approvals(id) ON DELETE SET NULL;

CREATE INDEX contacts_address_validation_approval_id_idx
ON contacts(address_validation_approval_id)
WHERE address_validation_approval_id IS NOT NULL;

ALTER TABLE return_addresses
ADD COLUMN address_validation_approval_id TEXT REFERENCES address_validation_approvals(id) ON DELETE SET NULL,
ADD COLUMN address_validation_fingerprint TEXT NOT NULL DEFAULT '';

CREATE INDEX return_addresses_address_validation_approval_id_idx
ON return_addresses(address_validation_approval_id)
WHERE address_validation_approval_id IS NOT NULL;
