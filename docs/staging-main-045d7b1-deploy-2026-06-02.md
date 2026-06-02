# Staging Main 045d7b1 Deploy - 2026-06-02

Status: current integrated `main` commit `045d7b1` deployed to
`snailmail-staging`; staging checks passed.

This report records the staging deploy for `045d7b1` (`Merge finalized TUI
address flow`). The release includes the finalized TUI address decision flow
and reviewer patch `1c66458` keeping up/down field navigation active during
blocked or needs-choice address states. It should support Sender/Recipient
structured address QA without modal edit traps, stolen printable keys, Preview
address decisions, or blocked-state arrow regressions.

Do not add secrets, invite codes, database URLs, raw Stripe Checkout URLs,
provider object IDs, checkout tokens, full addresses, or letter contents to
this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 045d7b1ec790730b08762d6aaada2ae69ab1276d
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
Release ID: MZzaeRX0025zqIaa0KgyY03X
Release version: 27
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT2DZGEJJ8K5ENNQP4CVD5GQ
Created: 2026-06-01T20:29:59Z
```

New release:

```text
Release ID: 3Ao2wbV00g5oQUDOb1wqJ7Zoe
Release version: 28
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT4AET5R0E2KEMNCDC5DBJ3S
Created: 2026-06-02T14:07:07Z
```

Machine status after deploy:

```text
api:  version 28, iad, started, 1/1 checks passing
sshd: version 28, iad, started, 1/1 checks passing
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
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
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
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
Backfill --apply: no
Secrets exposed: no
```
