# Staging Main 949dc0c Deploy - 2026-06-01

Status: current `main` commit `949dc0c` deployed to `snailmail-staging`;
staging checks passed.

This report records the controlled staging deploy after the TUI
minimal-keystroke flow and the integration patch routing TUI progression
through the app address-continue boundary were merged. Do not add secrets,
invite codes, database URLs, raw Stripe Checkout URLs, provider object IDs,
checkout tokens, full addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 949dc0c6506b32037e9c3e8741f3cdb54e08d278
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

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

No secret values were printed, recorded, changed, or committed.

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
Release ID: vOjyazkKK28j5u9kKmoP7y1m
Release version: 19
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT1M29JH3HTQZES6ZP0Q8EXH
Created: 2026-06-01T12:57:39Z
```

New release:

```text
Release ID: 51azqDBYY72aRcNR7KmJOkwM8
Release version: 20
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT1TEQTPWZQXKTREQNVK9H0F
Created: 2026-06-01T14:48:53Z
```

Machine status after deploy:

```text
api:  version 20, iad, started, 1/1 checks passing
sshd: version 20, iad, started, 1/1 checks passing
```

## Health And Runtime Evidence

API health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

SSHD ingress:

```text
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
```

Runtime env from the API process, redacted by mode only:

```text
payment_read_model=order_attempt
payment_provider=stripe
address_provider=lob
fulfillment_provider=fake
fulfillment_enabled=false
live_sends=false
worker_loop=false
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
LOB_API_BASE_URL=unset
```

## Guardrails

```text
Production resources created: no
Production config changed: no
Provider secrets changed: no
Payment read model: order_attempt
Payment read-model production flip: no
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
Backfill --apply: no
Secrets exposed: no
```

## Handoff

Staging now runs current `main` commit `949dc0c`, including the merged TUI
minimal-keystroke flow and the address-continue integration patch. The next
provider proof can proceed against the existing staging provider-test posture:
Lob address validation in test mode, Stripe test mode, payment reads on
`order_attempt`, fulfillment disabled, worker loop disabled, and live sends
disabled.
