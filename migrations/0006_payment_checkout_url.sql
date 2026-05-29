ALTER TABLE payment_intents
ADD COLUMN checkout_url TEXT NOT NULL DEFAULT '';
