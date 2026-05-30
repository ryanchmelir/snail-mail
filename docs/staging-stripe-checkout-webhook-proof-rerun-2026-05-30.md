# Staging Stripe Checkout/Webhook Proof Rerun - 2026-05-30

## Requested Operation

Run the real Fly staging Stripe checkout/webhook proof through the public
SSH/TUI path after Platform's dedicated IPv4 fix:

```text
ssh -p 23234 invite-<redacted>@snailmail-staging.fly.dev
```

The proof must create a Stripe test checkout through the TUI, verify the
first-party `/pay/{token}` redirect, complete Stripe Checkout in test mode,
verify webhook-driven payment state, and preserve a redacted report.

## Result

Partial proof succeeded, then stopped on a webhook configuration mismatch.

Succeeded:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI created a first-party short checkout link under
  `https://snailmail-staging.fly.dev/pay/<redacted-token>`.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe Checkout completed in test mode.
- Stripe reports the Checkout Session as `complete` and `paid`.

Stopped:

- The browser returned to `/pay/<redacted-token>/success`, but the first-party
  page remained in `Checking Payment`.
- The app database still has the legacy payment as `requires_action`, the
  dual-write payment attempt as `open`, and zero recorded payment events.
- A read-only Stripe API endpoint scan did not find the expected staging
  webhook endpoint:
  `https://snailmail-staging.fly.dev/webhooks/stripe`.

No `--apply` command was run. No payment read model was flipped. No `/pay`
runtime behavior was changed. Fulfillment and live sends remained disabled.

## Staging Target

Fly app:

```text
App: snailmail-staging
Org slug: stamps-sh
Current Fly release ID: P5jgApLBB04j3TyAeqn9jZ5zL
Release version: 7
Release status: complete
Release created: 2026-05-30T22:00:09Z
Image: registry.fly.io/snailmail-staging:deployment-01KSX9FXE86SSTS29QEV3ECNES
```

Recorded release and backup context:

```text
Reviewed SSH/TUI deploy commit: 2616ecf
SSH/TUI process group release: RGb7R06QQkobJSLAZV1meKb1z
Backup source: Fly Managed Postgres cluster snailmail-staging-pg
Backup ID: backup_1780173421_b0b7edea69682a3e
```

Health and guardrails:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
payment_provider: stripe
stripe_key_mode: test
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

The invite secret value was read only after explicit operator instruction and
is not recorded in this repo report. No database URLs, provider secrets,
checkout tokens, raw provider URLs, full addresses, or letter contents are
recorded here.

## Command Path

Operator-provided invite command shape:

```text
printf 'ssh -p 23234 invite-%s@snailmail-staging.fly.dev\n' "$INVITE_CODE"
```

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
The TUI created one Stripe-backed checkout for a synthetic test letter.
The TUI payment view showed the first-party short checkout link.
```

## Checkout And Redirect Proof

Redacted checkout result:

```text
Checkout token: redacted
Raw Stripe Checkout URL: redacted
First-party checkout URL host: snailmail-staging.fly.dev
First-party checkout path shape: /pay/<redacted-token>
TUI checkout result: created
Stripe redirect result: redirected from first-party /pay link to Stripe Checkout
Stripe mode: sandbox/test
Stripe Checkout completion: succeeded
Stripe return path: /pay/<redacted-token>/success
Return page result: Checking Payment
```

The browser return page is non-authoritative by design. It remained in
`Checking Payment` because the app had not recorded a webhook update.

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
charge.succeeded=1 pending_webhooks_total=0
payment_intent.created=1 pending_webhooks_total=0
checkout.session.completed=1 pending_webhooks_total=1
payment_intent.succeeded=1 pending_webhooks_total=0
```

Webhook endpoint scan:

```text
expected endpoint: https://snailmail-staging.fly.dev/webhooks/stripe
target_present: false
total_webhook_endpoints: 1
enabled_webhook_endpoints: 1
```

This is the stop-the-line mismatch for the proof. Stripe completed the test
Checkout, but the expected staging webhook endpoint is not configured in the
Stripe account, so staging cannot receive the authoritative payment event.

## App State Evidence

Read-only payment state inspection was run inside the Fly API process. It
printed only redacted IDs and aggregate state:

```text
payment_intents_by_status:
  requires_action=1
payment_attempts_by_status:
  open=1
mail_orders_by_status:
  payment_required=1
payment_events_by_type_status_last_30m:
  none=0
latest_payment_intent: status=requires_action has_checkout_session=true has_payment_intent=true created_at=2026-05-30T22:11:37Z updated_at=2026-05-30T22:11:38Z
latest_mail_order_for_payment: status=payment_required current_attempt=<redacted> paid_attempt= paid_at=
payment_attempts_for_order:
  attempt=1 status=open has_checkout_session=true has_payment_intent=true updated_at=2026-05-30T22:11:38Z paid_at=
latest_payment_events_count: 0
```

TUI refresh result:

```text
The TUI remained in waiting/checking payment state because no webhook event was
recorded by the app.
```

`/pay` post-payment result:

```text
Not treated as a paid-state proof because webhook convergence did not happen.
The success return page remained Checking Payment.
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
payment_intents_scanned: 1
groups_scanned: 1
orders_existing: 1
orders_to_create: 0
orders_created: 0
orders_to_update: 0
orders_updated: 0
attempts_existing: 1
attempts_to_create: 0
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

This confirms the dual-write order/attempt records exist for the checkout and
the dry-run auditor reports no structural issues. It does not prove paid state,
because the webhook was not received.

## Stop Conditions

This hit the proof plan stop conditions:

```text
Stripe webhook delivery is not 2xx for the expected staging endpoint.
TUI refresh does not converge to paid after Stripe Checkout completion.
/pay paid-state behavior cannot be accepted because authoritative webhook state
did not arrive.
```

## Next Safe Step

Coordinate with Platform or the Stripe account owner to create or enable the
test-mode Stripe webhook endpoint:

```text
https://snailmail-staging.fly.dev/webhooks/stripe
```

The endpoint must use the Fly staging `STRIPE_WEBHOOK_SECRET` and include the
checkout/payment events required by `docs/staging-stripe-checkout-webhook-proof-plan.md`.
After that, rerun the same SSH/TUI proof with a fresh synthetic checkout.

Do not run `--apply`, flip payment read models, alter `/pay` behavior, enable
fulfillment, or enable live sends before the webhook proof is accepted.

Resolution note: Platform configured the Stripe test-mode endpoint and updated
Fly's `STRIPE_WEBHOOK_SECRET` on 2026-05-30. See
`docs/staging-stripe-webhook-endpoint-config-2026-05-30.md`. Web Checkout
should rerun with a fresh checkout because the accepted endpoint did not exist
when this proof's Stripe Checkout completed.
