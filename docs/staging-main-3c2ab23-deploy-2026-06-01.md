# Staging Main 3c2ab23 Deploy - 2026-06-01

Status: current integrated `main` commit `3c2ab23` deployed to
`snailmail-staging`; staging checks passed.

This report records the staging deploy for `3c2ab23` (`Merge TUI launch
hydration fix`). The release includes Web Checkout `cf4da95` for Stripe
Checkout Link display suppression and expired checkout parity normalization,
TUI/UX `b67de28` for post-splash sender profile hydration, and the latest
merged Address/Fulfillment staging evidence docs. Do not add secrets, invite
codes, database URLs, raw Stripe Checkout URLs, provider object IDs, checkout
tokens, full addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 3c2ab2391d3084cdac0e7047b792f78a3b968733
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

## Pre-Deploy Checks

```text
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
go test ./...: passed
```

The checked-in staging config still runs only the `api` and `sshd` process
groups. API remains the migration owner; `sshd` runs with
`SNAILMAIL_RUN_MIGRATIONS=false`.

No secret values were printed, recorded, changed, or committed.

## Deploy

Command:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling \
  --remote-only \
  --depot=false
```

Previous release:

```text
Release ID: 9zA0gKNwwbBAqT3B3ZB7Rlb6
Release version: 25
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT27GGPHJWE0T2JCQ21HNTHN
Created: 2026-06-01T18:37:17Z
```

New release:

```text
Release ID: RGb7R06QQkobJSkYDQve9xvBR
Release version: 26
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT2AWANE069H2RJAT6RDQHN6
Created: 2026-06-01T19:35:55Z
```

Machine status after deploy:

```text
api:  version 26, iad, started, 1/1 checks passing
sshd: version 26, iad, started, 1/1 checks passing
```

## Health And Runtime Evidence

API health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

SSHD TCP ingress:

```text
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
```

Public SSH auth-boundary probe with a disposable redacted username:

```text
Remote protocol version 2.0, remote software version Go
SSH2_MSG_KEXINIT sent
SSH2_MSG_KEXINIT received
Server host key: ssh-ed25519 SHA256:56zWYgZF5AS15Nl2PMwr6OYUn6iLi8rdHk16USjpV0U
Authentications that can continue: publickey
invite-redacted@snailmail-staging.fly.dev: Permission denied (publickey).
```

This confirms public TCP on port `23234` reached the Go/Wish SSH auth
boundary before expected auth rejection.

Runtime env from the API process, redacted by mode only:

```text
SNAILMAIL_ENV=staging
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
```

## Guardrails

```text
Production resources created: no
Production DNS changed: no
Production secrets changed: no
Production payment settings changed: no
Provider secrets changed: no
Payment read model: order_attempt
Address validation provider: lob
Lob key mode: test
Stripe key mode: test
Fulfillment provider: fake
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
Backfill --apply: no
Secrets exposed: no
```
