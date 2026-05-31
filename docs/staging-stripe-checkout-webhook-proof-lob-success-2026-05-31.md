# Staging Stripe Checkout/Webhook Lob Validation Proof Success - 2026-05-31

## Requested Operation

Run a fresh Fly staging SSH/TUI Stripe proof after Platform deployed the fixed
checkout release, switched staging address validation to Lob test mode, and
enabled Stripe hosted Checkout branding.

Acceptance requires:

- first-party `/pay/<redacted-token>` link from SSH/TUI;
- hosted Stripe Checkout with stamps.sh branding;
- Stripe test payment completion;
- signed webhook convergence to paid;
- dark stamps.sh `/pay/<redacted-token>/success` return page with
  `Cache-Control: no-store`;
- post-paid `/pay/<redacted-token>` reopening without redirecting to Stripe;
- `recipient_validation_approved=true`;
- `return_validation_approved=true`;
- zero payment read parity mismatches.

The prior paid order
`order_1cce97c75b4c246b06baa592f3a46e47` was not reused.

## Result

Accepted proof result:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI validated and approved a fresh recipient address through Lob
  test-mode address validation.
- The TUI created a fresh first-party short checkout link under
  `https://snailmail-staging.fly.dev/pay/<redacted-token>`.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe hosted Checkout showed stamps.sh branding.
- Stripe Checkout completed in test mode and returned to
  `/pay/<redacted-token>/success`.
- The return page rendered the dark stamps.sh checkout return surface.
- `/pay/<redacted-token>/success` returned `Cache-Control: no-store`.
- Reopening `/pay/<redacted-token>` after paid state returned HTTP 200 on the
  first-party paid page and did not redirect to Stripe.
- The app persisted a signed Stripe `checkout.session.completed` event and
  converged legacy payment intent, payment attempt, mail order, and TUI state
  to paid.
- The fresh paid mail order has `recipient_validation_approved=true`.
- The current return address validation has `return_validation_approved=true`.
- Read-only legacy/order-attempt parity reported zero mismatches.

Fulfillment handoff candidate:

```text
mail_order_id: order_de63af5c7f76bd89b0ff7821bccf143e
use_for_lob_test_paid_order_preflight: yes
```

No `--apply` command was run. No payment read model was flipped. No `/pay`
runtime behavior was changed. Fulfillment remained disabled. Live sends and the
worker loop remained disabled.

## Staging Target

Fly app:

```text
App: snailmail-staging
Org slug: stamps-sh
Release version at initial target check: 17
Release version for final checkout/order evidence: 18
Fly release ID for final checkout/order evidence: rel_p98o26k6kp7pz3ld
Image: registry.fly.io/snailmail-staging:deployment-01KSZ29CCX2GMQ41VDWN3AQCET
api: version 18, iad, started, 1/1 checks passing
sshd: version 18, iad, started, 1/1 checks passing
```

Staging restarted from v17 to v18 before the final successful checkout. The
image and runtime shape remained the requested Lob/Stripe proof target.

Runtime guardrails:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_PAYMENT_PROVIDER=stripe
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_PROVIDER=fake
LOB_API_KEY_MODE=test
STRIPE_CHECKOUT_BRANDING_DISPLAY_NAME=stamps.sh
STRIPE_CHECKOUT_BRANDING_BACKGROUND_COLOR=#050505
STRIPE_CHECKOUT_BRANDING_BUTTON_COLOR=#e5483e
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
The TUI required address check before payment.
The TUI showed a Lob test-mode checked-address suggestion.
The checked recipient address was explicitly approved in the TUI.
The TUI created one fresh Stripe-backed checkout for a synthetic test letter.
The TUI payment view showed the first-party short checkout link.
```

Browser payment path:

```text
Opened: https://snailmail-staging.fly.dev/pay/<redacted-token>
Redirected to: Stripe hosted Checkout
Stripe Checkout title: stamps.sh
Stripe Checkout brand signal: stamps.sh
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
Stripe Checkout branding: stamps.sh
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
Dark style signal: --bg #050505 / background: var(--bg)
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
mail_order_id: order_de63af5c7f76bd89b0ff7821bccf143e
mail_order_status: paid
mail_order_created_at_utc: 2026-05-31T13:45:59Z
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
payment_intent_succeeded_event_present: false
payment_event_count_for_intent: 1
letter_state: payment_authorized
recipient_validation_present: true
recipient_validation_status: deliverable
recipient_validation_approved: true
recipient_validation_provider: lob
return_address_present: true
return_validation_present: true
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
fulfillment_submission_count_for_order_letter: 0
is_previous_rejected_order: false
```

The persisted app-side `checkout.session.completed` event is the acceptance
signal that Stripe delivered a signed webhook payload to the staging API. The
API persists this event only after verifying `Stripe-Signature` with the
deployed `STRIPE_WEBHOOK_SECRET`; that event converged app state to paid. A
separate `payment_intent.succeeded` event did not appear during the polling
window.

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
payment_intents_scanned: 7
users_scanned: 2
payment_views_compared: 7
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Issues And Warnings

Issues:

```text
none
```

Warnings:

```text
The successful checkout/order evidence was captured on Fly release v18 because
staging restarted after the initial v17 target check. The release uses the same
staging image and Lob/Stripe runtime shape requested for this proof.

The fresh recipient validation is Lob-backed and approved. The return address
validation is approved but was an existing saved validation with provider=fake.
The requested acceptance criterion was return_validation_approved=true.

Stripe delivered and the app persisted checkout.session.completed; no separate
payment_intent.succeeded event appeared during the polling window.
```

## Guardrails Preserved

```text
Fresh checkout created: yes
Prior paid order reused: no
Stripe mode: test
Payment read-model flip: no
/pay runtime behavior changed: no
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
