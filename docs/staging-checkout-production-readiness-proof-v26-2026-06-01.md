# Staging Checkout Production Readiness Proof v26 - 2026-06-01

Status: passed for the corrected production checkout readiness target. Fresh
staging SSH/TUI checkout on Fly release v26 completed Stripe test payment,
converged to paid through signed webhook delivery, rendered first-party
`no-store` return pages, and reported zero read-parity mismatches.

## Requested Operation

Run a fresh staging SSH/TUI checkout proof against Fly release v26:

- create a fresh first-party `/pay/<redacted-token>` link through SSH/TUI;
- verify hosted Stripe Checkout customer copy and payment-method surface;
- keep Apple Pay if Stripe presents it as a card-backed wallet;
- verify Link, Klarna, Bank, Amazon Pay, and other noisy non-card
  financing/account-transfer methods are gone;
- complete Stripe test payment;
- verify signed webhook convergence to paid state;
- verify `/pay/<redacted-token>/success` and post-paid
  `/pay/<redacted-token>` return `Cache-Control: no-store`;
- run limited and full payment read parity and require zero mismatches;
- keep fulfillment, live sends, worker loop, production config, read-model
  production settings, `/pay` runtime behavior, migrations, and all apply paths
  untouched.

## Result

Passed.

What passed:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI created a fresh first-party short checkout link under
  `https://snailmail-staging.fly.dev/pay/<redacted-token>`.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe hosted Checkout showed `stamps.sh` branding.
- Stripe hosted Checkout showed `stamps.sh letter` with plain
  `1 page letter` copy.
- No customer-visible USPS, rendering, Lob, provider-pipeline, or
  `snail-mail letter` copy was observed.
- Link, Klarna, Bank, Amazon Pay, Cash App Pay, PayPal, Affirm, Afterpay, and
  US bank account options were not visible.
- Apple Pay remained visible as a Stripe-hosted card wallet. This is accepted
  for launch under the corrected target.
- Card entry remained visible.
- Stripe test payment completed.
- TUI refresh converged to paid state: payment received, payment paid, mail
  paid and not queued.
- `/pay/<redacted-token>/success` returned `200` with
  `Cache-Control: no-store`.
- Reopening `/pay/<redacted-token>` after paid state returned `200` with
  `Cache-Control: no-store` and no Stripe redirect.
- Limited and full payment read parity both reported zero mismatches.

Copy note:

- Product preference now points toward item name `Letter`. This release still
  shows `stamps.sh letter`, which is simple and free of internal/provider copy,
  but not the preferred final label. Treat renaming the product line item to
  `Letter` as a polish follow-up unless product makes it a launch gate.

## Screenshot Evidence

Hosted Checkout surface before entering card details:

![Stripe Checkout v26 surface](staging-checkout-production-readiness-v26-surface-2026-06-01.png)

The screenshot intentionally excludes checkout tokens, raw Stripe URLs,
addresses, letter content, invite codes, provider secrets, and database URLs.

## Staging Target

Fly app:

```text
App: snailmail-staging
Org slug: stamps-sh
Requested deployed source: 3c2ab23
Observed Fly app version: 26
Observed Fly machine release metadata: rel_3d092n0378d3yjxm
Image: registry.fly.io/snailmail-staging:deployment-01KT2AWANE069H2RJAT6RDQHN6
api: version 26, iad, started, 1/1 checks passing
sshd: version 26, iad, started, 1/1 checks passing
```

Runtime posture observed from `flyctl status`:

```text
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_PAYMENT_PROVIDER=stripe
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_PUBLIC_BASE_URL=https://snailmail-staging.fly.dev
STRIPE_API_VERSION=2025-09-30.clover
STRIPE_CHECKOUT_BRANDING_DISPLAY_NAME=stamps.sh
STRIPE_CHECKOUT_BRANDING_BACKGROUND_COLOR=#050505
STRIPE_CHECKOUT_BRANDING_BUTTON_COLOR=#e5483e
STRIPE_CHECKOUT_BRANDING_BORDER_STYLE=rectangular
STRIPE_CHECKOUT_BRANDING_FONT_FAMILY=inconsolata
```

Health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

No database URLs, provider secrets, invite codes, checkout tokens, raw Stripe
URLs, full addresses, or letter contents are recorded here.

## Command Path

Public SSH path used:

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

TUI path:

```text
write start
sender profile loaded for the known staging proof identity
recipient entered with a documented Lob test-mode deliverable fixture shape
recipient address auto-continued as checked
letter body entered for synthetic test only
review -> enter payment
payment screen showed first-party /pay/<redacted-token>
browser completed Stripe test card payment
TUI r refresh
```

Browser path:

```text
Opened: https://snailmail-staging.fly.dev/pay/<redacted-token>
Redirected to: Stripe hosted Checkout
Observed title: stamps.sh
Observed mode signal: Sandbox
Completed Stripe test card payment
Returned to: https://snailmail-staging.fly.dev/pay/<redacted-token>/success
```

Header checks:

```text
GET /pay/<redacted-token>: 200
GET /pay/<redacted-token> Cache-Control: no-store
GET /pay/<redacted-token> Location header present: no
GET /pay/<redacted-token> body paid signal: yes
GET /pay/<redacted-token>/success: 200
GET /pay/<redacted-token>/success Cache-Control: no-store
GET /pay/<redacted-token>/success title: Payment Received - stamps.sh
GET /pay/<redacted-token>/success body dark return signal: yes
```

## Hosted Checkout Evidence

Observed customer-visible signals:

```text
stamps.sh
Sandbox
stamps.sh letter
$2.99
1 page letter
Apple Pay
Contact information
Payment method
Card
Card information
```

Observed absent/noisy method signals:

```text
Link: absent
Klarna: absent
Bank: absent
Amazon Pay: absent
Cash App Pay: absent
PayPal: absent
Affirm: absent
Afterpay: absent
US bank account: absent
```

Interpretation:

- `wallet_options[link][display]=never` suppressed the bulky Link save-info
  flow and Link-powered alternate funding list for this Checkout Session.
- Manual `payment_method_types[0]=card` kept Card visible.
- Apple Pay remained visible. Under the corrected product target, this is
  acceptable because it is a fast, card-backed Stripe-hosted wallet rather than
  noisy ecommerce financing or account-transfer clutter.
- If owner/operator later wants Apple Pay hidden too, Stripe documents that
  individual payment methods such as Apple Pay can be enabled or disabled from
  Dashboard payment method settings. That is a Stripe Dashboard/payment-method
  configuration decision, not a code-path bug in this proof.

Stripe references:

- Checkout Session `wallet_options.link.display=never`:
  <https://docs.stripe.com/api/checkout/sessions/create?api-version=2025-06-30.basil>
- Dashboard payment-method settings and Apple Pay/Google Pay controls:
  <https://docs.stripe.com/payments/dashboard-payment-methods>

## Parity Evidence

Limited parity command:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity --limit 25"'
```

Limited parity output:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 13
users_scanned: 4
payment_views_compared: 13
latest_open_compared: 4
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

Full parity command:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Full parity output:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 13
users_scanned: 4
payment_views_compared: 13
latest_open_compared: 4
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Guardrails

```text
Stripe test payment completed: yes
Signed webhook convergence evidenced by TUI paid refresh: yes
Backfill --apply run: no
Payment read model changed by this proof: no
Production payment read-model setting changed: no
/pay runtime behavior changed on staging: no
Fulfillment enabled: no
Fulfillment worker behavior changed: no
Live sends enabled: no
Production config changed: no
Migrations added or run outside deploy startup: no
Secrets exposed in repo: no
Checkout tokens or raw Stripe URLs recorded: no
```
