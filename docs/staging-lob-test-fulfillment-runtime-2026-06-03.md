# Staging Lob Test Fulfillment Runtime - 2026-06-03

Status: staging runtime configured and deployed for Lob test-mode fulfillment;
fresh paid-order auto-queue remains a product/app boundary blocker.

This record captures the Platform staging slice that changed Fly staging from a
fake/disabled fulfillment posture to real Lob test-mode fulfillment with an
always-on worker loop. Do not add secrets, database URLs, raw provider IDs,
checkout URLs, checkout tokens, full addresses, invite codes, PDF bytes, or
letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source code commit deployed: 01acc5be9036bbddc89724c71985ce200801d3f2
Config: deploy/fly/staging/fly.toml
```

No production resources, production DNS, production secrets, provider secrets,
or live-send settings were created or changed.

## Staging Runtime Change

The checked-in staging Fly config now sets:

```text
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_WORKER_OWNER=staging-lob-worker
SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS=60
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
```

The staging app now has a `worker` process group:

```text
api:    SNAILMAIL_RUN_MIGRATIONS=true  exec /app/snailmail-api
sshd:   SNAILMAIL_RUN_MIGRATIONS=false exec /app/snailmail-sshd
worker: SNAILMAIL_RUN_MIGRATIONS=false exec /app/snailmail-worker
```

API remains the only migration owner. The SSHD and worker process groups do not
run migrations.

## Pre-Deploy Checks

```text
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
Release ID: nRqjnzJmmaOq8HpKjAQz9oyp5
Release version: 38
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT5J276Z0Q0MTHKSWMN7Z51X
Created: 2026-06-03T01:39:12Z
```

New release:

```text
Release ID: og8k9ZRKKeO8MfOB2vLbeJzl
Release version: 39
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT5KDATQ03Z991JFJ2MK623Z
Created: 2026-06-03T02:02:47Z
```

Machine status after deploy:

```text
api:     version 39, iad, started, 1/1 checks passing
sshd:    version 39, iad, started, 1/1 checks passing
worker:  version 39, iad, started
worker:  version 39, iad, standby stopped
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

## Worker Evidence

Buffered Fly logs after release `v39`:

```text
snail-mail fulfillment provider: lob
fulfillment worker loop starting owner=staging-lob-worker interval_seconds=60 jitter_seconds=0 error_base_seconds=60 error_max_seconds=300 repeated_submit_error_runs=3
fulfillment worker outcome owner=staging-lob-worker claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 duration_ms=13 error=""
fulfillment worker outcome owner=staging-lob-worker claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 duration_ms=7 error=""
```

Read-only pending/problem submission check after deploy:

```text
snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 25
no fulfillment submissions matched
```

The worker started with the Lob provider and found no old pending/problem
submissions to submit.

## Admin And Support Surface Evidence

The current admin/support lookup still exposes fulfillment state without raw
provider IDs, checkout URLs, full addresses, or letter content. A known
previously documented staging support lookup was rerun with output filtered to
safe state/provider/presence fields:

```text
result: found
letter_state: submitted_to_provider
mail_order_status: paid
payment_state: paid
latest_attempt_status: paid
checkout_session_state: paid
recipient_validation_status: deliverable
recipient_validation_approved: true
recipient_validation_provider: lob
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
fulfillment_submission_status: submitted
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: true
support_next_action_collect_more_info: false
support_next_action_ask_customer_to_complete_payment: false
support_next_action_retry_payment: false
support_next_action_fulfillment_wait: true
support_next_action_investigate_fulfillment: false
support_next_action_investigate_data_mismatch: true
support_issue_count: 1
support_issue: recipient_address_validation_stale_mismatch
```

This is evidence that fulfillment/provider state is visible through the
redacted admin/support surface. It is not evidence of the new auto-submit
acceptance condition because it used an existing staging order.

## Fresh Paid Auto-Submit Blocker

The staging runtime can now submit queued pending fulfillment rows to Lob test
mode. The release did not prove that a fresh paid staging order auto-submits to
Lob because the current app boundary does not create a fulfillment submission
from the Stripe payment webhook.

Code boundary observed in the deployed source:

```text
PaymentWebhookService.Ingest records the payment event, syncs the payment
attempt, and advances paid letters to payment_authorized.
cmd/snailmail-worker claims and submits existing pending fulfillment
submissions.
snailmail-admin fulfillment queue paid-order is still the explicit command path
that creates a pending fulfillment submission for a paid order.
```

The missing behavior is an app-owned queue boundary that, after a signed Stripe
test-mode payment for a validated paid order, creates one pending Lob
fulfillment submission when staging fulfillment is enabled, Lob test mode is
active, and live sends remain disabled. Once that row exists, the deployed
worker loop should claim it and submit it to Lob test mode.

Suggested next owner slice:

```text
Add or approve the paid-webhook-to-fulfillment-queue boundary.
Create a fresh SSH/TUI staging checkout with approved recipient and return
validation.
Complete Stripe test payment.
Confirm the webhook creates one Lob pending fulfillment submission.
Confirm the staging worker submits it to Lob test mode.
Record redacted support/admin state and provider-presence evidence.
```

Until that boundary exists, an operator can use the explicit one-order queue
command for controlled preflight, but that is not the same as fresh paid-order
auto-submit.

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
Worker process group added to production: no
PDF bytes fetched or recorded: no
Checkout token recorded: no
Fresh paid checkout created by Platform: no
Backfill --apply: no
Secrets exposed: no
```
