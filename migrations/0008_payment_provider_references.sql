ALTER TABLE payment_intents
ADD COLUMN provider_checkout_session_id TEXT NOT NULL DEFAULT '',
ADD COLUMN provider_payment_intent_id TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX payment_intents_provider_checkout_session_id_idx
ON payment_intents(provider, provider_checkout_session_id)
WHERE provider_checkout_session_id <> '';

CREATE UNIQUE INDEX payment_intents_provider_payment_intent_id_idx
ON payment_intents(provider, provider_payment_intent_id)
WHERE provider_payment_intent_id <> '';
