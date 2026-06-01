# Staging Checkout Production Readiness Proof v25 - 2026-06-01

Status: stopped short of production-readiness approval. The fresh staging
checkout completed payment and proved the first-party paid return path, but the
hosted Stripe Checkout surface still showed alternate-method clutter and the
read-parity audit reported mismatches on existing staging data.

## Requested Operation

Run a fresh staging SSH/TUI checkout proof against Fly release v25:

- create a fresh first-party `/pay/<redacted-token>` link through SSH/TUI;
- prove hosted Stripe Checkout shows `stamps.sh letter` and plain page-count
  copy;
- prove hosted Checkout is card-focused with no crowded alternate-method list;
- complete Stripe test payment;
- verify signed webhook convergence to paid state;
- verify `/pay/<redacted-token>/success` and post-paid
  `/pay/<redacted-token>` return `Cache-Control: no-store`;
- run payment read parity;
- keep fulfillment, live sends, worker loop, production config, read-model
  production settings, `/pay` runtime behavior, and all apply paths untouched.

## Result

Stop-the-line mismatch.

What passed:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI created a fresh first-party short checkout link under
  `https://snailmail-staging.fly.dev/pay/<redacted-token>`.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe hosted Checkout showed `stamps.sh` branding.
- Stripe hosted Checkout showed `stamps.sh letter`.
- Stripe hosted Checkout showed plain `1 page letter` copy.
- No customer-visible USPS, rendering, Lob, or provider-pipeline copy was
  observed on hosted Checkout.
- Stripe test payment completed.
- The browser returned to `/pay/<redacted-token>/success`.
- TUI refresh converged to paid state: payment received, payment paid, mail
  paid and not queued.
- `/pay/<redacted-token>/success` returned `200` with
  `Cache-Control: no-store`.
- Reopening `/pay/<redacted-token>` after paid state returned `200` with
  `Cache-Control: no-store` and no Stripe redirect.

What failed:

- Hosted Checkout was not card-focused enough for launch. The page displayed
  Apple Pay and Link above the card form, and Bank plus Klarna below the card
  form.
- Full payment read parity returned 11 mismatches. All mismatches were on one
  existing expired checkout attempt where the legacy reader reported
  `canceled` while the order/attempt reader reported `expired`.

Because the launch-simple surface and parity gates failed, this proof is not
production checkout approval.

## Staging Target

Fly app:

```text
App: snailmail-staging
Org slug: stamps-sh
Requested deployed commit: f706dc8
Observed Fly app version: 25
Observed Fly machine release metadata: rel_6rx0yxl4xrjjypjo
Image: registry.fly.io/snailmail-staging:deployment-01KT27GGPHJWE0T2JCQ21HNTHN
api: version 25, iad, started, 1/1 checks passing
sshd: version 25, iad, started, 1/1 checks passing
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
browser completed Stripe test payment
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
GET /pay/<redacted-token>/success: 200
GET /pay/<redacted-token>/success Cache-Control: no-store
```

Parity command:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Parity output summary:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 10
users_scanned: 3
payment_views_compared: 10
latest_open_compared: 3
mismatches: 11
```

Mismatch summary:

```text
one existing expired checkout attempt differed:
legacy: canceled
order_attempt: expired
fields: payment_intent_status, state, presentation status, attempt state,
attempt payment_status, current/latest/history attempt state/payment_status
```

The audit remained read-only. It did not create checkout links, expire checkout
links, run apply, or change the runtime read model.

## Hosted Checkout Evidence

Observed customer-visible signals that passed:

```text
stamps.sh
Sandbox
stamps.sh letter
$2.99
1 page letter
Contact information
Payment method
Card
```

Observed customer-visible signals that failed the launch-simple target:

```text
Apple Pay
Link
Bank
Klarna
Powered by Link
```

Interpretation:

- The old product-copy blocker from release v24 is resolved in v25.
- The remaining hosted Checkout blocker is payment-method clutter.
- The current app code already sends `payment_method_types[0]=card`, but
  Stripe still displayed Link-powered alternate funding methods for this
  session.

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
Secrets exposed in repo: no
Checkout tokens or raw Stripe URLs recorded: no
```

## Follow-Up Implemented Locally

This branch adds two narrow fixes for the next deploy/rerun:

- Stripe Checkout Session creation now sends
  `wallet_options[link][display]=never` alongside the existing
  `payment_method_types[0]=card` request, so Link does not surface its wallet
  and alternate funding list for a launch-simple checkout.
- The legacy payment status reader now treats a canceled legacy payment intent
  with an expired checkout link as `expired` in the attempt/read model, matching
  the explicit order/attempt expired state after `checkout.session.expired`.

These changes were not present in Fly release v25. Rerun this proof after this
branch is deployed. If Apple Pay still appears and product wants strict
card-entry-only Checkout, coordinate a Stripe Dashboard wallet-method setting
or accept Apple Pay as the only launch wallet exception.
