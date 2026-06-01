# Staging Checkout Production Readiness Proof - 2026-06-01

Status: stopped before payment. Fresh staging checkout reached Stripe hosted
Checkout, but the hosted surface failed the production-readiness launch-simple
bar.

## Requested Operation

Run a fresh staging SSH/TUI checkout proof for production checkout readiness:

- create a fresh first-party `/pay/<redacted-token>` link through SSH/TUI;
- prove hosted Stripe Checkout is card-focused and stamps.sh branded;
- confirm no crowded alternate payment method list;
- confirm no internal USPS/rendering copy;
- complete Stripe test payment only if hosted Checkout passes the surface check;
- verify webhook convergence, no-store return page, and post-paid `/pay`
  behavior after payment;
- keep `--apply`, fulfillment, live sends, production config, and read-model
  mutation untouched.

## Result

Stop-the-line mismatch.

What passed:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI created a fresh first-party short checkout link under
  `https://snailmail-staging.fly.dev/pay/<redacted-token>`.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe hosted Checkout showed the `stamps.sh` page title / brand signal.

What failed:

- Stripe hosted Checkout still showed old product copy: `snail-mail letter`.
- Stripe hosted Checkout still showed internal mailing copy:
  `1 page USPS letter`.
- Stripe hosted Checkout showed a crowded alternate payment method list:
  Card, Cash App Pay, Klarna, and Bank.

Because the hosted Checkout surface failed the launch-simple contract, the
Stripe test payment was not completed from this proof. No webhook convergence,
post-paid `/pay` behavior, or paid-order evidence is claimed here.

## Staging Target

Fly app:

```text
App: snailmail-staging
Org slug: stamps-sh
Observed Fly app version: 24
Observed Fly machine release metadata: rel_gop4y7384rw12n89
Observed flyctl release id: Nj7oGMlVVpZ7JTgpgJmGXmMR
Image: registry.fly.io/snailmail-staging:deployment-01KT21JYQKQ1A81CHFRVHYDG7G
api: version 24, iad, started, 1/1 checks passing
sshd: version 24, iad, started, 1/1 checks passing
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

No database URLs, provider secrets, checkout tokens, raw Stripe URLs, full
addresses, or letter contents are recorded here.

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
```

Browser path:

```text
Opened: https://snailmail-staging.fly.dev/pay/<redacted-token>
Redirected to: Stripe hosted Checkout
Observed title: stamps.sh
Observed mode signal: Sandbox
Payment was not submitted because launch-simple checks failed.
```

## Hosted Checkout Evidence

Observed customer-visible body signals:

```text
stamps.sh
Sandbox
snail-mail letter
$2.99
1 page USPS letter
OR
Contact information
Payment method
Card
Cash App Pay
Klarna
Bank
```

Observed form/control signals:

```text
email input visible: yes
alternate payment method radios visible: card, cashapp, klarna, bank
submit button visible: yes
card-only field set visible before choosing methods: no
```

This fails the readiness contract because the current launch target is a
card-focused checkout with `stamps.sh letter` copy and no internal
USPS/rendering copy.

## Guardrails

```text
Stripe test payment completed: no
Stripe webhook convergence claimed: no
Paid order created by this proof: no
Backfill --apply run: no
Payment read model changed: no
/pay runtime behavior changed: no
Fulfillment enabled: no
Fulfillment worker behavior changed: no
Live sends enabled: no
Production config changed: no
Secrets exposed in repo: no
```

One unpaid/open Stripe Checkout Session was created through the normal
SSH/TUI checkout path. It should expire normally.

## Interpretation

Local current code already contains the intended hosted Checkout contract:

- `internal/app/stripe_checkout.go` sends `payment_method_types[0]=card`;
- the provider sets `stamps.sh letter`;
- page-count description is plain `letter` copy;
- tests assert no dynamic/automatic payment methods and no internal product
  copy terms.

The staging evidence therefore points to one of two issues:

- Fly staging release v24 is not running the current checkout simplification
  despite being the current app release; or
- another runtime path is creating the Stripe Checkout Session with old params.

Next step: deploy or verify current main on staging, confirm the deployed
`snailmail-sshd` binary contains the checkout simplification, then rerun a
fresh SSH/TUI checkout proof. Do not complete payment or use this run as launch
readiness evidence until hosted Checkout passes the launch-simple check.
