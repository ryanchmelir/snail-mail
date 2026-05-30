# Staging Stripe Webhook Endpoint Config - 2026-05-30

Status: Stripe test-mode webhook endpoint configured for Fly staging.

This report records the Platform slice that configured Stripe webhook delivery
for Web Checkout's staging SSH/TUI proof. Do not add Stripe API keys, webhook
signing secrets, checkout URLs, provider object IDs, database URLs, invite
codes, addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Stripe mode: test
Webhook URL: https://snailmail-staging.fly.dev/webhooks/stripe
Fly secret updated by name: STRIPE_WEBHOOK_SECRET
```

## Actions Taken

Read-only Stripe endpoint scan first showed no endpoint for the staging URL:

```text
matching_endpoints=0
```

One exact-URL endpoint from a failed local create/import attempt was deleted
before the final create because Stripe only returns the endpoint signing secret
at creation time. That endpoint had not been imported into Fly and could not be
used safely.

Created a new Stripe test-mode webhook endpoint for:

```text
https://snailmail-staging.fly.dev/webhooks/stripe
```

Configured enabled events:

```text
checkout.session.completed
checkout.session.async_payment_succeeded
checkout.session.async_payment_failed
checkout.session.expired
payment_intent.succeeded
payment_intent.payment_failed
payment_intent.canceled
payment_intent.processing
```

The endpoint's generated signing secret was piped directly into Fly as
`STRIPE_WEBHOOK_SECRET`:

```bash
printf 'STRIPE_WEBHOOK_SECRET=<endpoint-signing-secret>\n' \
  | flyctl secrets import -a snailmail-staging
```

The signing secret is not recorded in repo docs, chat, shell output, or the
handoff.

## Verification

Stripe endpoint scan after configuration:

```text
matching_endpoints=1
livemode=false
status=enabled
events=checkout.session.async_payment_failed,checkout.session.async_payment_succeeded,checkout.session.completed,checkout.session.expired,payment_intent.canceled,payment_intent.payment_failed,payment_intent.processing,payment_intent.succeeded
```

Fly secret status:

```text
STRIPE_SECRET_KEY: deployed
STRIPE_WEBHOOK_SECRET: deployed
SNAILMAIL_DATABASE_URL: deployed
SNAILMAIL_INVITE_CODES: deployed
```

Runtime health after the Fly secret deploy:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
api:  version 8, iad, started, 1/1 checks passing
sshd: version 8, iad, started, 1/1 checks passing
```

Runtime mode checks from the API Machine:

```text
stripe_secret_key_mode=test
stripe_webhook_secret_shape=configured
fulfillment_enabled=false
live_sends=false
worker_loop=false
payment_provider=stripe
address_provider=fake
```

No synthetic Stripe webhook was sent from this slice. Web Checkout should rerun
the SSH/TUI proof with a fresh checkout so Stripe emits a real
`checkout.session.completed` event tied to the new staged payment attempt.

## Web Checkout Handoff

Rerun the staging SSH/TUI proof with a fresh synthetic checkout:

```text
SSH host: snailmail-staging.fly.dev
SSH port: 23234
Stripe webhook endpoint: https://snailmail-staging.fly.dev/webhooks/stripe
Stripe endpoint mode: test
Stripe endpoint status: enabled
Stripe webhook secret source: Fly STRIPE_WEBHOOK_SECRET updated from endpoint signing secret
```

Expected proof progression:

```text
TUI creates first-party /pay/<redacted-token> link.
/pay/<redacted-token> redirects to Stripe Checkout.
Stripe test Checkout completes as paid.
Stripe delivers signed webhook to /webhooks/stripe.
Fly API accepts the webhook with 2xx.
TUI refresh converges to paid.
/pay/<redacted-token> no longer redirects to Stripe after paid state is recorded.
```

Do not reuse the previous proof checkout as acceptance evidence. Its completion
happened before the staging webhook endpoint was configured.

## Guardrails Preserved

```text
Stripe mode: test
Payment read-model flip: no
/pay runtime changes: no
Web Checkout --apply run: no
Fulfillment enabled: no
Fulfillment worker loop: no
Fulfillment live sends: no
Live Lob sends: no
Secrets committed or printed in this report: no
```
