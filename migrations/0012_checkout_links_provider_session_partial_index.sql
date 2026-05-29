DROP INDEX IF EXISTS checkout_links_provider_session_idx;

CREATE UNIQUE INDEX checkout_links_provider_session_idx
ON checkout_links(provider, provider_checkout_session_id)
WHERE provider_checkout_session_id <> '';
