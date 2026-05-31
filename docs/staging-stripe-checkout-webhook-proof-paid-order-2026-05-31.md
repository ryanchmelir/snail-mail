# Staging Stripe Checkout/Webhook Paid-Order Proof - 2026-05-31

## Requested Operation

Run a fresh Fly staging SSH/TUI checkout proof against the deployed release:

- create one synthetic paid letter through SSH/TUI;
- complete Stripe Checkout in test mode;
- verify webhook convergence;
- verify `/pay/<redacted-token>/success` renders the stamps.sh return page with
  `Cache-Control: no-store`;
- verify reopening `/pay/<redacted-token>` after paid state does not redirect to
  Stripe;
- preserve a redacted proof report;
- include one approved staging `mail_order_id` for Fulfillment's Lob test-mode
  paid-order preflight.

## Result

Payment and webhook proof succeeded, but the Fulfillment handoff candidate did
not meet the approved-order requirement.

Succeeded:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI created a fresh first-party short checkout link under
  `https://snailmail-staging.fly.dev/pay/<redacted-token>`.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe Checkout completed in test mode and returned to
  `/pay/<redacted-token>/success`.
- The return page rendered the new stamps.sh checkout return surface.
- `/pay/<redacted-token>/success` returned `Cache-Control: no-store`.
- Reopening `/pay/<redacted-token>` after paid state returned HTTP 200 on the
  first-party paid page and did not redirect to Stripe.
- Signed Stripe webhooks converged app state to paid.
- TUI refresh converged to `Payment received` / `Payment: paid`.
- Read-only legacy/order-attempt parity still reported zero mismatches.

Stop-the-line finding:

- The fresh paid order did not carry an approved recipient validation snapshot.
- The order is therefore not approved for Fulfillment's Lob test-mode
  paid-order preflight.
- No approved `mail_order_id` is available from this proof run.

The fresh paid order observed during this proof was:

```text
mail_order_id: order_1cce97c75b4c246b06baa592f3a46e47
status: paid
recipient_validation_present: false
recipient_validation_approved: false
return_validation_approved: true
fulfillment_submission_count_for_order_letter: 0
use_for_lob_test_paid_order_preflight: no
```

Do not use that order as Fulfillment's Lob test-mode paid-order preflight
candidate until a fresh checkout on a release with recipient validation wired
into checkout creation produces an approved order snapshot.

No `--apply` command was run. No payment read model was flipped. No `/pay`
runtime behavior was changed. Fulfillment remained disabled. Live sends and the
worker loop remained disabled.

## Staging Target

Fly app:

```text
App: snailmail-staging
Org slug: stamps-sh
Release version: 16
Fly release ID: rel_8ld7y41p1dp0ynwo
Release status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSZ03EZZZD55QCBW3FEDM4TW
```

Repo context:

```text
Local main/worktree baseline: 1f16050 Merge branch 'codex/payment-return-design'
```

Health and guardrails:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
api: version 16, iad, started, 1/1 checks passing
sshd: version 16, iad, started, 1/1 checks passing
payment_provider: stripe
payment_read_model: order_attempt
address_provider: fake
fulfillment_enabled: false
fulfillment_provider: fake
live_sends: false
worker_loop: false
```

No database URLs, provider secrets, checkout tokens, raw provider URLs, full
addresses, or letter contents are recorded here.

## Command Path

Public SSH path used for the proof:

```text
ssh -tt -i <existing-proof-key> \
  -p 23234 \
  -o IdentitiesOnly=yes \
  -o PreferredAuthentications=publickey \
  -o RequestTTY=force \
  -o ConnectTimeout=10 \
  -o StrictHostKeyChecking=accept-new \
  staging@snailmail-staging.fly.dev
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

The checkout was completed with the bundled Playwright runtime against the
fresh first-party pay link. This did not change app state except through the
normal Stripe Checkout browser flow.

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
Return page title: Payment Received - stamps.sh
Return page body signal: $ ssh stamps.sh checkout return / Payment Received
```

Return page header check:

```text
GET /pay/<redacted-token>/success: HTTP 200
Cache-Control: no-store
Content-Type: text/html; charset=utf-8
Body signal: Payment Received / checkout return / ssh stamps.sh
```

Post-payment `/pay` behavior:

```text
GET /pay/<redacted-token>: HTTP 200
Cache-Control: no-store
Content-Type: text/html; charset=utf-8
Body signal: Payment Received / checkout return / ssh stamps.sh
Redirect to Stripe: no
```

## App State Evidence

Read-only payment state inspection was run inside the Fly API process. It used
the deployed database URL from process environment but did not print the URL,
provider ids, checkout URLs, addresses, or letter contents.

Fresh paid order probe:

```text
staging_paid_order_probe=true
mail_order_id: order_1cce97c75b4c246b06baa592f3a46e47
mail_order_status: paid
mail_order_created_at_utc: 2026-05-31T12:34:10Z
mail_order_paid_at_present: true
current_attempt_id_present: true
paid_attempt_id_present: true
payment_attempt_status: paid
payment_attempt_number: 1
payment_provider: stripe
attempt_provider_checkout_session_present: true
attempt_provider_payment_intent_present: true
legacy_payment_intent_status: succeeded
legacy_provider_checkout_session_present: true
legacy_provider_payment_intent_present: true
checkout_session_completed_event_present: true
payment_intent_succeeded_event_present: true
payment_event_count_for_intent: 2
letter_state: payment_authorized
recipient_validation_present: false
recipient_validation_status:
recipient_validation_approved: false
recipient_validation_provider:
return_address_present: true
return_validation_present: true
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
fulfillment_submission_count_for_order_letter: 0
mail_orders_by_status:
  paid: 4
  payment_required: 1
```

The app-side payment events above are the acceptance signal that Stripe
delivered signed webhook payloads to the staging API. The API persists these
events only after verifying `Stripe-Signature` with the deployed
`STRIPE_WEBHOOK_SECRET`.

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
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Result:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 5
users_scanned: 2
payment_views_compared: 5
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Root Cause

The SSH runtime wired `AddressValidationService` into the TUI, but the
persistent `CheckoutService` was created without `WithAddressValidationService`.
With Stripe, the checkout coordinator is installed behind `CheckoutService`; if
the checkout service is not given the address-validation service, the
coordinator also never receives it.

Result: the TUI could display address-check actions, but checkout creation did
not enforce or snapshot approved recipient validation onto the saved letter and
dual-written `mail_orders` row.

## Follow-Up Fix

This branch now wires the SSH runtime checkout service with
`WithAddressValidationService(addressValidationService)` before installing the
Stripe checkout coordinator. The existing coordinator address-gate test was
expanded to assert the dual-written `mail_orders.recipient_address_validation_id`
also matches the approved validation.

A fresh staging checkout on a release containing that fix is required before
Fulfillment can receive an approved Lob test-mode paid-order candidate.

## Issues And Warnings

Issues:

```text
recipient_validation_missing_on_fresh_paid_order
no_approved_lob_preflight_mail_order_id_available
```

Warnings:

```text
The payment/webhook portion of the proof succeeded, but the Fulfillment
handoff portion must stop until a fresh paid order is created on a fixed
release and proves recipient_validation_approved=true.
```

## Guardrails Preserved

```text
Stripe mode: test
Payment read-model flip: no
/pay runtime behavior changed during staging proof: no
Web Checkout --apply run: no
Fulfillment enabled: no
Fulfillment worker loop: no
Fulfillment live sends: no
Live Lob sends: no
Secrets committed or printed in this report: no
Checkout tokens committed or printed in this report: no
Raw Stripe URLs committed or printed in this report: no
Addresses or letter contents committed or printed in this report: no
```
