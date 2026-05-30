# Fulfillment Alert Routing Decision

Status: Fly staging webhook target configured and smoke verified
Date: 2026-05-30

Fulfillment alert delivery currently uses the `FulfillmentAlertSink` interface
with structured log delivery in `cmd/snailmail-worker`. A minimal HTTPS webhook
sink is now available behind the same interface. Provider logic stays out of
commands and the TUI.

Live sends remain blocked until either:

- the webhook sink is configured and verified in the target environment, or
- principal/product explicitly approves a log-only pilot exception.

For Fly staging, use the existing `snailmail-staging` HTTPS API as the first
webhook target:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=https://snailmail-staging.fly.dev/internal/fulfillment-alerts/staging-sink
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=<Fly secret>
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
```

This adds no new paid infrastructure, no third-party account, and no live-send
capability. The receiver requires a Bearer token and writes only alert metadata
to app logs. It does not write to Postgres, call Lob, enable fulfillment, or
start the worker loop.

## Fly Staging Evidence

Recorded on 2026-05-30:

```text
FLY_APP=snailmail-staging
FLY_REGION=iad
Release ID=8z4AyglQQDp4BTZ6x4qp4DaO1
Deployed commit=0e1dfd4
Image=registry.fly.io/snailmail-staging:deployment-01KSX7W2N1W1VE02TEA50D3TZM
Process groups=api only
Machine size=shared-cpu-1x:256MB
```

Secret configured by name only:

```text
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN
```

Smoke command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment alerts webhook-smoke --confirm-alert-smoke"'
```

Smoke output:

```text
fulfillment_alert_webhook_smoke=true
sink: webhook
url_host: snailmail-staging.fly.dev
token_configured: true
timeout_seconds: 5
```

Receiver log evidence:

```text
fulfillment alert webhook received owner=platform-staging-smoke source=admin_smoke code=fulfillment_alert_webhook_smoke severity=info count=1 consecutive_runs=1
```

Security/guardrail checks:

```text
Unauthenticated POST to the staging target returned HTTP 401.
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
```

Fulfillment reran the smoke after syncing to `main` and observed the same
successful output with `SNAILMAIL_FULFILLMENT_ENABLED=false`,
`SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`, and
`SNAILMAIL_FULFILLMENT_WORKER_LOOP=false`.

## Current Alert Surface

The worker emits structured alert records for:

- `fulfillment_retry_exhausted`
- `fulfillment_submission_unknown`
- `fulfillment_worker_error`
- `fulfillment_repeated_submit_errors`
- `fulfillment_submit_errors`
- `fulfillment_lease_conflicts`

The log sink writes stable key/value-shaped lines including alert source, owner,
code, severity, count, consecutive run count, timestamps, and message. Webhook
mode preserves that log delivery and also posts redacted JSON records to the
configured HTTPS endpoint. Logs must be centrally collected with retention
before a log-only pilot can be approved.

## Decision Options

### Option A: Routed Webhook Sink

Configure the implemented webhook sink:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=https://...
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=...
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
```

The sink preserves the existing alert record shape, avoids full addresses and
letter bodies through conservative payload redaction, and fails visibly without
interrupting successful provider submission after the worker has already
recorded local state.

Minimum acceptance:

- worker startup reports the configured sink type;
- delivery failures are logged as alert delivery errors;
- `go test ./internal/app -run TestFulfillmentWebhookAlertSinkDeliversRedactedAlert -count=1`
  proves alert delivery and redaction behavior;
- the staging target accepts a synthetic alert through:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment alerts webhook-smoke --confirm-alert-smoke"'
```

- the live-send preflight includes a routed-alert smoke check before any worker
  start or live-send command.

### Option B: Log-Only Pilot Exception

Accept structured logs as the only pilot alert sink for the first controlled
live send. This is an exception, not the general launch posture.

Minimum acceptance:

- principal and product explicitly approve log-only alerting for the pilot;
- the approval record names the operator watching logs during the send window;
- worker logs are centrally collected and searchable during the send window;
- the pilot is one-shot only, batch size `1`, with loop mode disabled;
- the operator watches for all page-severity alert codes and stops immediately
  on any alert, retry scheduling, unknown submission, lease conflict, or
  provider submit error.

## Log-Only Exception Template

```text
Fulfillment alert routing decision: LOG-ONLY PILOT EXCEPTION
Date:
Exact release commit:
Environment:
Pilot size:
Worker mode: one-shot
Worker batch size: 1
Central log system:
Log retention:
Operator watching logs:
Principal approver:
Product approver:
Accepted alert codes:
- fulfillment_retry_exhausted
- fulfillment_submission_unknown
- fulfillment_worker_error
- fulfillment_repeated_submit_errors
- fulfillment_submit_errors
- fulfillment_lease_conflicts
Stop owner:
Stop conditions:
Notes:
```

Without a completed log-only exception template or a verified routed webhook
sink in the target environment, alert routing remains a live-send blocker.
