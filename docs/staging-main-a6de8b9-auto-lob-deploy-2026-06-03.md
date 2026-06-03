# Staging Main a6de8b9 Auto Lob Deploy - 2026-06-03

Status: integrated `main` commit `a6de8b9` deployed to
`snailmail-staging`; runtime checks passed. Better Stack Log Shipper remains
blocked on missing owner-provided sink credentials/search access.

This report records the staging deploy that includes the paid webhook to
fulfillment queue boundary, Lob test-mode worker submission path, staging Lob
fulfillment runtime config, finalized launch Write flow, and Stripe-owned
Letter Preview.

Do not add secrets, database URLs, raw provider IDs, checkout URLs, checkout
tokens, full addresses, invite codes, PDF bytes, or letter contents to this
document.

## Target

```text
Fly app: snailmail-staging
Fly org display name: stamps.sh
Fly org slug: stamps-sh
Region: iad
Source commit deployed: a6de8b9d48716f3df70dc103ec292603caf026f3
Config: deploy/fly/staging/fly.toml
```

No production resources, production DNS, production secrets, provider secrets,
or live-send settings were created or changed.

## Pre-Deploy Checks

```text
flyctl orgs list: resolved staging/production org slug as stamps-sh
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
git diff --check: passed
go test ./...: passed
go vet ./...: passed
```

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
Release ID: og8k9ZRKKeO8MfOB2vLbeJzl
Release version: 39
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT5KDATQ03Z991JFJ2MK623Z
Created: 2026-06-03T02:02:47Z
```

New release:

```text
Release ID: JLxbo4k22JZxnTqlbRMPDD0n
Release version: 40
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT5MW5Y6K2FEPCKPPHY7N71A
Created: 2026-06-03T02:28:21Z
```

Machine status after deploy:

```text
api:     version 40, iad, started, 1/1 checks passing
sshd:    version 40, iad, started, 1/1 checks passing
worker:  version 40, iad, started
worker:  version 40, iad, standby stopped
```

The stopped worker is Fly's standby machine for host failover.

## Health, Public Web, And SSH Evidence

API health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

Public pages:

```text
/: 200
/pricing: 200
/faq: 200
/support: 200
/privacy: 200
/terms: 200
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

This confirms public TCP on port `23234` reached the Go/Wish SSH auth boundary
before expected auth rejection.

## Runtime Env Evidence

Runtime env from the API process, redacted by mode only:

```text
process_group=api
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=lob
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_WORKER_OWNER=staging-lob-worker
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_DATABASE_URL_PRESENT=true
```

Runtime env from the worker process, redacted by mode only:

```text
process_group=worker
SNAILMAIL_FULFILLMENT_PROVIDER=lob
LOB_API_KEY_MODE=test
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_WORKER_OWNER=staging-lob-worker
SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS=60
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_DATABASE_URL_PRESENT=true
```

## Worker Log Evidence

Buffered Fly logs after release `v40`:

```text
fulfillment worker loop stopped runs=26 last_error=""
snail-mail fulfillment provider: lob
fulfillment worker loop starting owner=staging-lob-worker interval_seconds=60 jitter_seconds=0 error_base_seconds=60 error_max_seconds=300 repeated_submit_error_runs=3
fulfillment worker outcome owner=staging-lob-worker claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 duration_ms=15 error=""
fulfillment worker outcome owner=staging-lob-worker claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 duration_ms=7 error=""
fulfillment worker outcome owner=staging-lob-worker claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 duration_ms=8 error=""
```

A separate log scan found no non-empty `error`, `panic`, `fatal`, or fulfillment
alert delivery error matches in the buffered staging logs.

Read-only pending/problem submission check after deploy:

```text
snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 25
no fulfillment submissions matched
```

## Better Stack Log Shipper

Resolved Fly org:

```text
flyctl orgs list: stamps.sh uses slug stamps-sh
```

Current Fly apps in `stamps-sh` after the staging deploy:

```text
fly-builder-proud-feather-680
snailmail-staging
```

No Fly Log Shipper app exists yet in `stamps-sh`.

Prepared repo config:

```text
deploy/fly/staging-log-shipper/fly.toml
```

Prepared staging log shipper footprint:

```text
Fly app: snailmail-staging-log-shipper
Fly org slug: stamps-sh
Region: iad
Image: ghcr.io/superfly/fly-log-shipper:latest
Subject filter: logs.snailmail-staging.>
Queue: snailmail-staging-log-shipper
Public exposure: none
Sink: Better Stack Logs
```

Required secrets to set on the Log Shipper app only:

```text
ACCESS_TOKEN
BETTER_STACK_SOURCE_TOKEN
BETTER_STACK_INGESTING_HOST
```

Do not set Better Stack secrets on `snailmail-staging` or any production app.

Implementation remains blocked because this worktree/process did not have:

```text
BETTER_STACK_SOURCE_TOKEN
BETTER_STACK_INGESTING_HOST
Better Stack dashboard/API/search access for the sample query proof
```

The process environment and local env files did not contain Better Stack or
Logtail secret names. Creating an unconfigured Log Shipper app would not prove
central log delivery, so Platform did not create or deploy an inert shipper.

Prepared command path after owner provides the missing inputs through an
approved secret channel:

```bash
export FLY_ORG_CLI="stamps-sh"
export LOG_SHIPPER_APP="snailmail-staging-log-shipper"

flyctl apps create "$LOG_SHIPPER_APP" --org "$FLY_ORG_CLI"

flyctl secrets set -a "$LOG_SHIPPER_APP" --stage \
  ACCESS_TOKEN="<readonly-fly-org-token>" \
  BETTER_STACK_SOURCE_TOKEN="<better-stack-source-token>" \
  BETTER_STACK_INGESTING_HOST="<better-stack-ingesting-host>"

flyctl deploy \
  --config deploy/fly/staging-log-shipper/fly.toml \
  --app "$LOG_SHIPPER_APP" \
  --remote-only
```

The readonly Fly org token should be generated and set without recording it in
docs, chat, or shell transcripts. Better Stack receipt/search proof should
capture only redacted app/process labels such as `snailmail-staging`, `api`,
`sshd`, and `worker`.

## Guardrails

```text
Production resources created: no
Production DNS changed: no
Production secrets changed: no
Provider secrets changed: no
Payment settings changed: no
Payment read model: order_attempt
Address validation provider: lob
Lob key mode: test
Stripe key mode: test
Fulfillment provider: lob
Fulfillment enabled: yes, staging only
Fulfillment worker loop enabled: yes, staging only
Live Lob sends enabled: no
Better Stack secrets set on product app: no
Log Shipper app created: no, blocked on sink credentials/search access
PDF bytes fetched or recorded: no
Checkout token recorded: no
Backfill --apply: no
Secrets exposed: no
```
