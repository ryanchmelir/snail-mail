ALTER TABLE fulfillment_submissions
ADD COLUMN IF NOT EXISTS attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
ADD COLUMN IF NOT EXISTS last_attempt_at TIMESTAMPTZ,
ADD COLUMN IF NOT EXISTS next_attempt_at TIMESTAMPTZ,
ADD COLUMN IF NOT EXISTS lease_owner TEXT NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS lease_expires_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS fulfillment_submissions_due_idx
ON fulfillment_submissions(status, next_attempt_at, lease_expires_at, created_at ASC)
WHERE status IN ('pending', 'submission_unknown');

CREATE INDEX IF NOT EXISTS fulfillment_submissions_lease_idx
ON fulfillment_submissions(lease_owner, lease_expires_at)
WHERE lease_owner <> '';
