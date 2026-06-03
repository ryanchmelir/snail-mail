# Staging Main a6de8b9 Auto Lob Deploy - 2026-06-03

Status: integrated `main` commit `a6de8b9` deployed to
`snailmail-staging`; runtime checks passed. Better Stack Log Shipper deployed
and configured with the owner-provided Better Stack source. Better Stack
searchable query proof still needs read/query access or owner dashboard proof.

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

Fly Log Shipper app:

```text
Fly app: snailmail-staging-log-shipper
Fly org slug: stamps-sh
Region: iad
Config: deploy/fly/staging-log-shipper/fly.toml
Subject filter: logs.snailmail-staging.>
Queue: snailmail-staging-log-shipper
Public exposure: none
Sink: Better Stack Logs
```

Log Shipper release:

```text
Release ID: 2wL4Q5033yzLKTV4gne6VYK0
Release version: 1
Status: complete
Image: ghcr.io/superfly/fly-log-shipper:latest
Created: 2026-06-03T02:35:34Z
```

Log Shipper machine status:

```text
app:  version 1, iad, started
app:  version 1, iad, standby stopped
```

Secrets set on the Log Shipper app only, redacted by name/digest:

```text
ORG: deployed
ACCESS_TOKEN: deployed, value not recorded
BETTER_STACK_SOURCE_TOKEN: deployed, value not recorded
BETTER_STACK_INGESTING_HOST: deployed, value not recorded
```

No Better Stack secrets were set on `snailmail-staging` or any production app.

Log Shipper startup evidence:

```text
Configured sinks:
better-stack
Vector healthchecks: passed
Vector started: true
Sink error/unauthorized/drop scan: no matches
```

Fresh post-shipper product logs generated for ingestion proof, redacted:

```text
api: fulfillment alert webhook received owner=platform-staging-smoke source=admin_smoke code=fulfillment_alert_webhook_smoke severity=info
sshd: staging connect <redacted-remote> true [] dumb 80 24 SSH-2.0-OpenSSH_9.9
worker: fulfillment worker outcome owner=staging-lob-worker claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 error=""
```

Local limitation:

```text
Better Stack searchable query proof was not completed from this environment.
The owner-provided Better Stack source token and ingesting host are ingestion
credentials, not query credentials. A Better Stack dashboard/API query proof
requires owner Better Stack access or Query API credentials.
```

Owner follow-up after dashboard/search proof:

```text
Rotate the Better Stack source token after ingestion/search proof.
Rotate the Fly readonly org token if the owner wants a short-lived proof token.
```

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
Log Shipper app created: yes, staging only
Log Shipper app deployed: yes
Better Stack searchable query proof: not verified locally; needs owner dashboard/API query access
PDF bytes fetched or recorded: no
Checkout token recorded: no
Backfill --apply: no
Secrets exposed: no
```
