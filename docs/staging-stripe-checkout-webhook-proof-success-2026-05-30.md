# Staging Stripe Checkout/Webhook Proof Success - 2026-05-30

## Requested Operation

Rerun the real Fly staging Stripe checkout/webhook proof through the public
SSH/TUI path after Platform configured the Stripe test-mode webhook endpoint
and updated Fly `STRIPE_WEBHOOK_SECRET`.

The proof must create a fresh checkout through SSH/TUI, verify the first-party
`/pay/{token}` redirect, complete Stripe Checkout in test mode, verify
webhook-driven payment state, and preserve a redacted report.

## Result

Accepted proof result:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI created a fresh first-party short checkout link under
  `https://snailmail-staging.fly.dev/pay/<redacted-token>`.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe Checkout completed in test mode and returned to
  `/pay/<redacted-token>/success`.
- The branded first-party return page showed `Payment Received`.
- The app recorded signed Stripe webhook events.
- The legacy payment intent converged to `succeeded`.
- The dual-write payment attempt converged to `paid`.
- The TUI payment view converged to `Payment received` / `Payment: paid`.
- Reopening `/pay/<redacted-token>` after paid state returned the first-party
  paid page with `Cache-Control: no-store` and did not redirect to Stripe.

No `--apply` command was run. No payment read model was flipped. No `/pay`
runtime behavior was changed. Fulfillment and live sends remained disabled.

## Staging Target

Fly app:

```text
App: snailmail-staging
Org slug: stamps-sh
Current Fly release ID: p2xOXzMKKYnx1CGKjwmPRle9
Release version: 8
Release status: complete
Release created: 2026-05-30T22:30:45Z
Image: registry.fly.io/snailmail-staging:deployment-01KSX9FXE86SSTS29QEV3ECNES
```

Repo and backup context:

```text
Repo baseline: 09e1617 Merge branch 'codex/platform-staging-stripe-webhook'
Reviewed SSH/TUI deploy commit: 2616ecf
SSH/TUI process group release: RGb7R06QQkobJSLAZV1meKb1z
Backup source: Fly Managed Postgres cluster snailmail-staging-pg
Backup ID: backup_1780173421_b0b7edea69682a3e
```

Health and guardrails:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
api: version 8, iad, started, 1/1 checks passing
sshd: version 8, iad, started, 1/1 checks passing
payment_provider: stripe
stripe_key_mode: test
stripe_webhook_secret: configured
address_provider: fake
fulfillment_enabled: false
live_sends: false
worker_loop: false
```

Secret names checked without revealing values:

```text
SNAILMAIL_DATABASE_URL: deployed
SNAILMAIL_CHECKOUT_LINK_SECRET: deployed
STRIPE_SECRET_KEY: deployed
STRIPE_WEBHOOK_SECRET: deployed
SNAILMAIL_INVITE_CODES: deployed
```

The invite value was not recorded. No database URLs, provider secrets,
checkout tokens, raw provider URLs, full addresses, or letter contents are
recorded here.

## Command Path

Public SSH path used for the proof:

```text
ssh -tt -i <temporary-proof-key> \
  -l invite-<redacted> \
  -p 23234 \
  -o IdentitiesOnly=yes \
  -o PreferredAuthentications=publickey \
  -o RequestTTY=force \
  -o ConnectTimeout=10 \
  -o StrictHostKeyChecking=accept-new \
  -o UserKnownHostsFile=<temporary-known-hosts> \
  snailmail-staging.fly.dev
```

Observed result:

```text
Public SSH rendered the staging TUI.
The TUI created one fresh Stripe-backed checkout for a synthetic test letter.
The TUI payment view showed the first-party short checkout link.
```

Browser payment path:

```text
Opened: https://snailmail-staging.fly.dev/pay/<redacted-token>
Redirected to: Stripe hosted Checkout
Payment mode: Stripe test mode
Card used: Stripe generic successful test card
Returned to: https://snailmail-staging.fly.dev/pay/<redacted-token>/success
Return page title: Payment Received - stamps.sh
```

The in-app browser reached Stripe but could not type into Stripe's secure
fields because its virtual clipboard bridge was unavailable in this session.
The same fresh checkout link was then completed with the bundled Playwright
runtime after installing the local Chromium binary. This did not change app
state except through the normal Stripe Checkout browser flow.

## Checkout And Redirect Evidence

Redacted checkout result:

```text
Checkout token: redacted
Raw Stripe Checkout URL: redacted
First-party checkout URL host: snailmail-staging.fly.dev
First-party checkout path shape: /pay/<redacted-token>
TUI checkout result: created
Stripe redirect result: redirected from first-party /pay link to Stripe Checkout
Stripe Checkout completion: paid
Stripe return path: /pay/<redacted-token>/success
Return page result: Payment Received
```

Post-payment `/pay` behavior:

```text
GET /pay/<redacted-token>: HTTP 200
Cache-Control: no-store
Content-Type: text/html; charset=utf-8
Body signal: Payment Received
Redirect to Stripe: no
```

## Stripe And Webhook Evidence

Read-only Stripe state inspection was run inside the Fly API process using the
deployed test-mode Stripe secret. It printed only status/count evidence and did
not print provider IDs, checkout URLs, or secrets.

Stripe result:

```text
stripe_key_mode: test
latest_db_provider_refs: has_checkout_session=true has_payment_intent=true
stripe_checkout_session: status=complete payment_status=paid has_payment_intent=true hosted_url_present=false
```

Related Stripe events in the last 45 minutes:

```text
checkout.session.completed=1
payment_intent.succeeded=1
charge.succeeded=1
payment_intent.created=1
```

Webhook endpoint scan:

```text
expected endpoint: https://snailmail-staging.fly.dev/webhooks/stripe
target_present: true
status: enabled
covers_checkout_completed: true
covers_payment_intent_succeeded: true
enabled_event_count: 8
```

The app-side payment events below are the acceptance signal that Stripe
delivered signed webhook payloads to the staging API. The API only persists
these events after verifying `Stripe-Signature` with the deployed
`STRIPE_WEBHOOK_SECRET`.

## App State Evidence

Read-only payment state inspection was run inside the Fly API process. It
printed only redacted IDs and aggregate state:

```text
payment_intents_by_status:
  requires_action=1
  succeeded=1
payment_attempts_by_status:
  open=1
  paid=1
mail_orders_by_status:
  paid=1
  payment_required=1
payment_events_by_type_status_last_30m:
  checkout.session.completed:succeeded=1
  payment_intent.succeeded:succeeded=1
latest_payment_intent: status=succeeded has_checkout_session=true has_payment_intent=true created_at=2026-05-30T22:39:03Z updated_at=2026-05-30T22:44:34Z
latest_mail_order_for_payment: status=paid current_attempt=<redacted> paid_attempt=<redacted> paid_at=2026-05-30T22:44:33Z
payment_attempts_for_order:
  attempt=1 status=paid has_checkout_session=true has_payment_intent=true updated_at=2026-05-30T22:44:33Z paid_at=2026-05-30T22:44:33Z
latest_payment_events_count: 2
```

The older `requires_action`/`open` rows are from the previous proof attempt
that completed before the staging webhook endpoint existed. They are not used
as acceptance evidence for this proof.

TUI refresh result:

```text
Payment received.
Mail: paid, not queued yet
Payment: paid
```

## Read-Only Consistency Check

Command path:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run"'
```

Result:

```text
mode: dry-run
payment_intents_scanned: 2
groups_scanned: 2
orders_existing: 2
orders_to_create: 0
orders_created: 0
orders_to_update: 0
orders_updated: 0
attempts_existing: 2
attempts_to_create: 0
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

This confirms the dual-write order/attempt rows remain structurally consistent
after the successful webhook-driven payment.

## Issues And Warnings

Issues:

```text
none
```

Warnings:

```text
The in-app browser automation layer could not type into Stripe secure fields
because its virtual clipboard bridge was unavailable. The proof continued with
bundled Playwright against the same fresh checkout link.
```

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
