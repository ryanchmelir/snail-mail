# Fulfillment Alert Routing Decision

Status: webhook sink implemented; target routing verification or explicit
exception still pending
Date: 2026-05-30

Fulfillment alert delivery currently uses the `FulfillmentAlertSink` interface
with structured log delivery in `cmd/snailmail-worker`. A minimal HTTPS webhook
sink is now available behind the same interface. Provider logic stays out of
commands and the TUI.

Live sends remain blocked until either:

- the webhook sink is configured and verified in the target environment, or
- principal/product explicitly approves a log-only pilot exception.

Fly staging check on 2026-05-30: alert delivery was not verified because
`snailmail-staging` did not have `SNAILMAIL_FULFILLMENT_ALERT_SINK` or
`SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL` configured. See
`docs/fulfillment-staging-alert-routing-smoke-2026-05-30.md`.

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
- the live-send preflight includes a routed-alert smoke check.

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
