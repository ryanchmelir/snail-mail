CREATE TABLE fulfillment_submissions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    letter_id TEXT NOT NULL REFERENCES letters(id) ON DELETE CASCADE,
    rendered_artifact_id TEXT NOT NULL REFERENCES rendered_artifacts(id) ON DELETE CASCADE,
    payment_intent_id TEXT NOT NULL REFERENCES payment_intents(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    provider TEXT NOT NULL,
    provider_submission_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    failure_code TEXT NOT NULL DEFAULT '',
    failure_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    submitted_at TIMESTAMPTZ,
    accepted_at TIMESTAMPTZ,
    mailed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    UNIQUE (user_id, idempotency_key)
);

CREATE UNIQUE INDEX fulfillment_submissions_provider_submission_id_idx
ON fulfillment_submissions(provider, provider_submission_id)
WHERE provider_submission_id <> '';

CREATE UNIQUE INDEX fulfillment_submissions_active_letter_idx
ON fulfillment_submissions(letter_id)
WHERE status IN ('pending', 'submission_unknown', 'submitted', 'accepted');

CREATE INDEX fulfillment_submissions_letter_id_updated_at_idx ON fulfillment_submissions(letter_id, updated_at DESC);
CREATE INDEX fulfillment_submissions_status_created_at_idx ON fulfillment_submissions(status, created_at ASC);
CREATE INDEX fulfillment_submissions_payment_intent_id_idx ON fulfillment_submissions(payment_intent_id);

CREATE TABLE fulfillment_events (
    id TEXT PRIMARY KEY,
    submission_id TEXT NOT NULL REFERENCES fulfillment_submissions(id) ON DELETE CASCADE,
    letter_id TEXT NOT NULL REFERENCES letters(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_event_id TEXT NOT NULL DEFAULT '',
    provider_submission_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    from_status TEXT NOT NULL,
    to_status TEXT NOT NULL,
    message TEXT NOT NULL,
    raw_payload_redacted TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX fulfillment_events_provider_event_id_idx
ON fulfillment_events(provider, provider_event_id)
WHERE provider_event_id <> '';

CREATE INDEX fulfillment_events_submission_id_created_at_idx ON fulfillment_events(submission_id, created_at ASC);
CREATE INDEX fulfillment_events_letter_id_created_at_idx ON fulfillment_events(letter_id, created_at ASC);
CREATE INDEX fulfillment_events_user_id_created_at_idx ON fulfillment_events(user_id, created_at DESC);
