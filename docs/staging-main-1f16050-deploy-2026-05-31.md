# Staging Main 1f16050 Deploy - 2026-05-31

Status: current `main` commit `1f16050` deployed to `snailmail-staging`;
staging checks passed.

This report records the staging deploy/update after the payment return page
restyle plus TUI/public web accent polish landed on `main`. Do not add secrets,
invite codes, database URLs, raw Stripe URLs, provider object IDs, checkout
tokens, full addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Reviewed main commit: 1f16050e0e82533a25f57f803b7a1236fedbd58f
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

## Pre-Deploy Checks

```text
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
go test ./...: passed
go vet ./...: passed
```

The checked-in staging config still runs only the `api` and `sshd` process
groups. API remains the migration owner; `sshd` runs with
`SNAILMAIL_RUN_MIGRATIONS=false`.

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
Release ID: JLxbo4k22JZxnTapJYkO427NA
Release version: 15
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSYZ06AYH8SJHCGDE1ZFDYFT
```

New release:

```text
Release ID: DD1znLMGG6J1jF9jGevLBABPY
Release version: 16
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSZ03EZZZD55QCBW3FEDM4TW
Created: 2026-05-31T12:29:39Z
```

Machine status after deploy:

```text
api:  version 16, iad, started, 1/1 checks passing
sshd: version 16, iad, started, 1/1 checks passing
```

## API And Public Web Checks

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

No checkout token or raw Stripe Checkout URL was requested or recorded.

## Payment Return Pages

Token checkout return routes were checked with a deliberately invalid token to
avoid creating or exposing a real checkout token:

```text
/pay/<redacted-token>/success: status=410, title=Checkout Link Expired - stamps.sh, Cache-Control=no-store, label=checkout return
/pay/<redacted-token>/cancel: status=410, title=Checkout Link Expired - stamps.sh, Cache-Control=no-store, label=checkout return
```

Stripe fallback return pages:

```text
/payments/stripe/success: status=200, title=Payment Received - stamps.sh, Cache-Control=no-store, label=checkout return
/payments/stripe/cancel: status=200, title=Payment Canceled - stamps.sh, Cache-Control=no-store, label=checkout return
```

Headless Chrome visual/status check for
`https://snailmail-staging.fly.dev/payments/stripe/success`:

```text
title=Payment Received - stamps.sh
labelText=checkout return
statusText=Payment Received
commandText=$ ssh stamps.sh
cursorColor=rgb(229, 72, 62)
panelBorder=rgb(36, 33, 29)
mainVisible=true
bodyTextHasReturnCopy=true
```

Conclusion: the deployed fallback return page renders the new checkout-return
layout and uses `Cache-Control: no-store`. Token-specific checkout return pages
also return `Cache-Control: no-store`.

## Runtime Guardrails

Runtime env from the API process:

```text
payment_read_model=order_attempt
payment_provider=stripe
address_provider=fake
fulfillment_provider_default=fake
fulfillment_enabled=false
worker_loop=false
live_sends=false
LOB_API_KEY_MODE=test
```

Startup logs showed both process groups still using the flipped payment read
model:

```text
api:  snail-mail payment read model: order_attempt
sshd: snail-mail payment read model: order_attempt
```

Provider-test posture after this deploy:

- Local and unit tests keep fake providers for deterministic behavior.
- Staging continues to use real Stripe test mode and has the Lob test key
  present as a Fly secret.
- Address validation remains `fake` until the Address-owned Lob staging switch
  is explicitly approved and executed.
- Fulfillment remains disabled; the worker loop and live sends remain disabled.

```text
Production resources created: no
Payment read model: order_attempt
Payment read-model production flip: no
Fulfillment enabled: no
Worker loop enabled: no
Live Lob sends enabled: no
Backfill --apply: no
Secrets exposed: no
```

## Handoff

Staging is updated to current `main` commit `1f16050` and is ready for Web
Checkout, TUI, Address, Fulfillment, and Public Web staging smoke work that
respects the guardrails above.
