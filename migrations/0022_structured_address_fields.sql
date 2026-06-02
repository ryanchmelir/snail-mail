ALTER TABLE contacts
    ADD COLUMN address_street1 TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_street2 TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_city TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_state TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_postal_code TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_country TEXT NOT NULL DEFAULT 'US';

ALTER TABLE return_addresses
    ADD COLUMN address_street1 TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_street2 TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_city TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_state TEXT NOT NULL DEFAULT '',
    ADD COLUMN address_postal_code TEXT NOT NULL DEFAULT '';
