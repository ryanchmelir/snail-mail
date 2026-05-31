# Staging Main 5a9f1ca Lob/Stripe Deploy - 2026-05-31

Status: current `main` baseline `5a9f1ca` plus staging-only Stripe Checkout
branding and Lob address-validation config deployed to `snailmail-staging`;
staging checks passed.

This report records the controlled staging deploy/config slice. Do not add
secrets, invite codes, database URLs, raw Stripe Checkout URLs, provider object
IDs, checkout tokens, full addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Reviewed main baseline: 5a9f1ca95c34bfe8a9f963347d087c269f81b8bd
Deployed source commit: 2afeaed96d206fac68ae594fd0b839b7bbe18f2a
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

## Scope

- Added hosted Stripe Checkout `branding_settings` support for Checkout
  Session creation.
- Set staging-only hosted Checkout branding env vars:
  display name `stamps.sh`, background `#050505`, button/accent `#e5483e`,
  rectangular border style, and `inconsolata` font family.
- Switched staging address validation from `fake` to `lob`.
- Kept Stripe test mode, Lob test mode, payment reads on `order_attempt`,
  fulfillment disabled, worker loop disabled, and live sends disabled.
- Did not configure production Stripe branding.
- Did not add custom or embedded payment UI.
- Did not reuse the previous paid staging order for Fulfillment because it
  lacked an approved recipient validation snapshot.

## Pre-Deploy Checks

```text
git diff --check: passed
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
go test ./...: passed
go vet ./...: passed
```

The checked-in staging config still runs only the `api` and `sshd` process
groups. API remains the migration owner; `sshd` runs with
`SNAILMAIL_RUN_MIGRATIONS=false`.

Staging secret names present before deploy:

```text
SNAILMAIL_CHECKOUT_LINK_SECRET
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
SNAILMAIL_DATABASE_URL
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN
SNAILMAIL_INVITE_CODES
LOB_API_KEY
```

No secret values were printed, recorded, or committed.

## Deploy

Command:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

Previous release:

```text
Release ID: DD1znLMGG6J1jF9jGevLBABPY
Release version: 16
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSZ03EZZZD55QCBW3FEDM4TW
```

New release:

```text
Release ID: e03j7MNppPA38TDXpw2ypNgm
Release version: 17
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSZ29CCX2GMQ41VDWN3AQCET
Created: 2026-05-31T13:07:56Z
```

Machine status after deploy:

```text
api:  version 17, iad, started, 1/1 checks passing
sshd: version 17, iad, started, 1/1 checks passing
```

## API, Web, And SSH Checks

Health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

Public routes:

```text
/: status=200, title=stamps.sh - Real mail, sent like code.
/pricing: status=200, title=Pricing - stamps.sh
/faq: status=200, title=FAQ - stamps.sh
/support: status=200, title=Support - stamps.sh
/privacy: status=200, title=Privacy - stamps.sh
/terms: status=200, title=Terms - stamps.sh
/payments/stripe/success: status=200, title=Payment Received - stamps.sh
/payments/stripe/cancel: status=200, title=Payment Canceled - stamps.sh
```

Public SSH/TUI ingress:

```text
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
```

Stripe webhook endpoint posture:

```text
POST https://snailmail-staging.fly.dev/webhooks/stripe without signature: 400
response shape: webhook signature invalid
```

Admin no-op:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "/app/snailmail-admin --help >/tmp/snailmail-admin-help && echo admin_help_ok"'

admin_help_ok
```

Payment parity spot check:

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
```

## Runtime Posture

Runtime env from the API process, redacted by mode only:

```text
payment_read_model=order_attempt
payment_provider=stripe
address_provider=lob
fulfillment_provider=fake
fulfillment_enabled=false
worker_loop=false
live_sends=false
stripe_api_version=2025-09-30.clover
stripe_brand_display=stamps.sh
stripe_brand_background=#050505
stripe_brand_button=#e5483e
stripe_brand_border=rectangular
stripe_brand_font=inconsolata
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
LOB_API_BASE_URL=unset
```

Startup logs showed both process groups still using the flipped payment read
model:

```text
api:  snail-mail payment read model: order_attempt
sshd: snail-mail payment read model: order_attempt
```

## Stripe Checkout Branding Evidence

A fresh unpaid Stripe test-mode Checkout Session was created for hosted
Checkout branding verification only. The raw Checkout URL and provider IDs were
not recorded.

Stripe API response, redacted:

```text
id_present=true
livemode=false
hosted_checkout_url_present=true
checkout_url_host=checkout.stripe.com
branding_display_name=stamps.sh
branding_background_color=#050505
branding_button_color=#e5483e
branding_border_style=rectangular
branding_font_family=inconsolata
```

Headless Chrome check of the fresh hosted Checkout page:

```text
http_status=200
title=stamps.sh
page_text_has_display_name=true
page_text_has_pay_action=true
body_background=rgb(5, 5, 5)
button_background=rgb(229, 72, 62)
button_border_radius=0px
```

Conclusion: hosted Stripe Checkout in test mode accepts and renders the
requested staging brand shape. The app continues to use hosted Checkout
Sessions; no custom or embedded payment UI was added.

## Payment Return Pages

Token checkout return routes were checked with a deliberately invalid token to
avoid creating or exposing a real checkout token:

```text
/pay/<redacted-token>/success: status=410, title=Checkout Link Expired - stamps.sh, Cache-Control=no-store
/pay/<redacted-token>/cancel: status=410, title=Checkout Link Expired - stamps.sh, Cache-Control=no-store
```

Stripe fallback return pages:

```text
/payments/stripe/success: status=200, title=Payment Received - stamps.sh, Cache-Control=no-store
/payments/stripe/cancel: status=200, title=Payment Canceled - stamps.sh, Cache-Control=no-store
```

Headless Chrome visual/status check for
`https://snailmail-staging.fly.dev/payments/stripe/success`:

```text
status=200
Cache-Control=no-store
title=Payment Received - stamps.sh
labelText=checkout return
statusText=Payment Received
commandText=$ ssh stamps.sh
cssAccent=#e5483e
cssBg=#050505
bodyBackground=rgb(5, 5, 5)
hasStripeRed=true
mainVisible=true
bodyTextHasReturnCopy=true
```

Conclusion: the deployed fallback return page remains dark, stamps.sh-styled,
and `Cache-Control: no-store`. Token-specific checkout return pages also return
`Cache-Control: no-store`.

## Guardrails

```text
Production resources created: no
Production Stripe branding changed: no
Payment read model: order_attempt
Payment read-model production flip: no
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
Backfill --apply: no
Checkout read-model flip outside staging: no
Secrets exposed: no
Previous paid staging order reused for Fulfillment: no
```

## Handoff

Staging is updated from current `main` baseline `5a9f1ca` with hosted Stripe
Checkout branding and Lob test-mode address validation active. Web Checkout
should use a fresh staging SSH/TUI checkout for the next proof so the new order
contains an approved recipient validation snapshot before any Fulfillment
handoff.
