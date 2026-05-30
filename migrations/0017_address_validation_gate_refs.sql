ALTER TABLE letters
ADD COLUMN recipient_address_validation_id TEXT REFERENCES address_validations(id);

ALTER TABLE mail_orders
ADD COLUMN recipient_address_validation_id TEXT REFERENCES address_validations(id);
