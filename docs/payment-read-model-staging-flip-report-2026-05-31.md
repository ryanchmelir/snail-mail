# Payment Read-Model Staging Flip Report - 2026-05-31

Status: staging payment reads flipped to `order_attempt`; limited and full
parity checks passed before and after deploy.

This report records the controlled Fly staging deploy that serves payment
status reads from `MailOrder` / `PaymentAttempt`. Do not add secrets, database
URLs, invite codes, checkout tokens, raw Stripe URLs, provider object IDs, full
addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Reviewed main commit: 0a21e4bcac4eb94eb5106bec2d370b32317bc1dc
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

## Backup

Fresh Fly Managed Postgres backup captured before the parity checks and deploy:

```text
MPG cluster: snailmail-staging-pg
MPG cluster ID: dzx6qo6mj6krjpv5
Backup ID: backup_1780229241_b7ce6ac73631d1c8
Backup type: full
Backup status: completed
```

## Pre-Deploy State

Current staging release before the payment-read flip:

```text
Release ID: 4Y6bmgkVVz56RfkLK3zQa5NZm
Release version: 13
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSXZT2492Y8CE1K06D42K5Q8
Created: 2026-05-31T03:24:27Z
```

The staging config in current `main` sets:

```text
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
```

## Pre-Deploy Parity

Limited parity command:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity --limit 25"'
```

Limited parity output:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 3
users_scanned: 2
payment_views_compared: 3
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

Full parity command:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Full parity output:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 3
users_scanned: 2
payment_views_compared: 3
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Lob Test-Mode Staging Secret

The staging Lob test key was set as a Fly secret after confirming the local
operator value was test-mode. The value was not printed or committed.

```text
Fly secret set: LOB_API_KEY
Fly secret status: deployed
Observed mode in running API process: test
Intermediate Fly release from secret set: version 14, release ID wkDoezBKKpMDgu61onLnA1K5j
```

Runtime fulfillment defaults stayed disabled and fake-provider backed:

```text
fulfillment_provider_default=fake
fulfillment_enabled=false
worker_loop=false
live_sends=false
```

The explicit operator override path is available for the next Fulfillment proof:

```text
SNAILMAIL_FULFILLMENT_PROVIDER=lob
LOB_API_KEY_MODE=test
```

The admin paid-order command path was checked with `--help` only. No order was
queued, no Lob submission was created, no worker loop was started, and no live
send setting was enabled.

## Deploy

Pre-deploy validation:

```text
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
go test ./...: passed
go vet ./...: passed
```

Deploy command:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

New release:

```text
Release ID: JLxbo4k22JZxnTapJYkO427NA
Release version: 15
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSYZ06AYH8SJHCGDE1ZFDYFT
Created: 2026-05-31T12:10:29Z
```

Machine status after deploy:

```text
api:  version 15, iad, started, 1/1 checks passing
sshd: version 15, iad, started, 1/1 checks passing
```

## Post-Deploy Verification

Health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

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

Startup logs showed both process groups using the flipped payment read model:

```text
api:  snail-mail payment read model: order_attempt
sshd: snail-mail payment read model: order_attempt
```

Public SSH diagnostic used a temporary disposable key and a fake invite-like
username. It intentionally did not consume or expose a real invite code.

```text
ssh -vvv -tt -p 23234 invite-<redacted>@snailmail-staging.fly.dev true
public_ssh_rc=255
Connecting to snailmail-staging.fly.dev [137.66.13.150] port 23234.
Connection established.
Remote protocol version 2.0, remote software version Go
SSH2_MSG_KEXINIT received
SSH2_MSG_SERVICE_ACCEPT received
Permission denied (publickey).
```

## Post-Deploy Parity

Limited parity output:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 3
users_scanned: 2
payment_views_compared: 3
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

Full parity output:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 3
users_scanned: 2
payment_views_compared: 3
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Guardrails

```text
Production resources created: no
Payment read-model production flip: no
Backfill --apply: no
Fulfillment enabled: no
Worker loop enabled: no
Live Lob sends enabled: no
Lob fulfillment default provider enabled: no
Lob user-letter submission run: no
Secrets exposed: no
```

## Handoff

Staging now serves payment status reads from `MailOrder` / `PaymentAttempt`
using `SNAILMAIL_PAYMENT_READ_MODEL=order_attempt`. Parity remained clean
before and after the flip. Fulfillment can use the next explicit operator path
with `SNAILMAIL_FULFILLMENT_PROVIDER=lob` and the deployed `LOB_API_KEY` test
secret while keeping fulfillment disabled, worker loop disabled, and live sends
disabled.
