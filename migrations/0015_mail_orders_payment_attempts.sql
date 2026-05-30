CREATE TABLE mail_orders (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    letter_id TEXT NOT NULL REFERENCES letters(id) ON DELETE CASCADE,
    rendered_artifact_id TEXT NOT NULL REFERENCES rendered_artifacts(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    status TEXT NOT NULL,
    currency TEXT NOT NULL,
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
    artifact_hash TEXT NOT NULL,
    page_count INTEGER NOT NULL CHECK (page_count > 0),
    receipt_email TEXT NOT NULL DEFAULT '',
    return_name TEXT NOT NULL DEFAULT '',
    return_address_lines JSONB NOT NULL DEFAULT '[]'::jsonb,
    current_attempt_id TEXT,
    paid_attempt_id TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    paid_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    refunded_at TIMESTAMPTZ,
    UNIQUE (user_id, idempotency_key),
    UNIQUE (user_id, letter_id, rendered_artifact_id)
);

CREATE INDEX mail_orders_user_id_created_at_idx ON mail_orders(user_id, created_at DESC);
CREATE INDEX mail_orders_letter_id_idx ON mail_orders(letter_id);
CREATE INDEX mail_orders_artifact_id_idx ON mail_orders(rendered_artifact_id);
CREATE INDEX mail_orders_status_idx ON mail_orders(status);

CREATE TABLE payment_attempts (
    id TEXT PRIMARY KEY,
    order_id TEXT NOT NULL REFERENCES mail_orders(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    attempt_number INTEGER NOT NULL CHECK (attempt_number > 0),
    retry_of_attempt_id TEXT REFERENCES payment_attempts(id) ON DELETE SET NULL,
    superseded_by_attempt_id TEXT REFERENCES payment_attempts(id) ON DELETE SET NULL,
    idempotency_key TEXT NOT NULL,
    provider TEXT NOT NULL,
    provider_intent_id TEXT NOT NULL,
    provider_checkout_session_id TEXT NOT NULL DEFAULT '',
    provider_payment_intent_id TEXT NOT NULL DEFAULT '',
    checkout_url TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    currency TEXT NOT NULL,
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
    provider_status TEXT NOT NULL DEFAULT '',
    failure_code TEXT NOT NULL DEFAULT '',
    failure_message TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    processing_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ,
    failed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    expired_at TIMESTAMPTZ,
    superseded_at TIMESTAMPTZ,
    UNIQUE (order_id, attempt_number),
    UNIQUE (user_id, idempotency_key),
    UNIQUE (provider, provider_intent_id)
);

ALTER TABLE mail_orders
ADD CONSTRAINT mail_orders_current_attempt_fk
FOREIGN KEY (current_attempt_id) REFERENCES payment_attempts(id) ON DELETE SET NULL,
ADD CONSTRAINT mail_orders_paid_attempt_fk
FOREIGN KEY (paid_attempt_id) REFERENCES payment_attempts(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX payment_attempts_provider_checkout_session_id_idx
ON payment_attempts(provider, provider_checkout_session_id)
WHERE provider_checkout_session_id <> '';

CREATE UNIQUE INDEX payment_attempts_provider_payment_intent_id_idx
ON payment_attempts(provider, provider_payment_intent_id)
WHERE provider_payment_intent_id <> '';

CREATE UNIQUE INDEX payment_attempts_active_order_idx
ON payment_attempts(order_id)
WHERE status IN ('open', 'processing');

CREATE UNIQUE INDEX payment_attempts_paid_order_idx
ON payment_attempts(order_id)
WHERE status = 'paid';

CREATE INDEX payment_attempts_order_id_attempt_number_idx ON payment_attempts(order_id, attempt_number ASC);
CREATE INDEX payment_attempts_user_id_created_at_idx ON payment_attempts(user_id, created_at DESC);
CREATE INDEX payment_attempts_status_idx ON payment_attempts(status);
