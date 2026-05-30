# Fulfillment Alert Routing Decision

Status: pending principal/product decision
Date: 2026-05-30

Fulfillment alert delivery currently uses the `FulfillmentAlertSink` interface
with structured log delivery in `cmd/snailmail-worker`. This is enough to keep
provider logic out of commands and the TUI, but it is not routed alerting by
itself.

Live sends remain blocked until either:

- a real routed sink is implemented and verified, or
- principal/product explicitly approves a log-only pilot exception.

## Current Alert Surface

The worker emits structured alert records for:

- `fulfillment_retry_exhausted`
- `fulfillment_submission_unknown`
- `fulfillment_worker_error`
- `fulfillment_repeated_submit_errors`
- `fulfillment_submit_errors`
- `fulfillment_lease_conflicts`

The log sink writes stable key/value-shaped lines including alert source, owner,
code, severity, count, consecutive run count, timestamps, and message. Logs must
be centrally collected with retention before a log-only pilot can be approved.

## Decision Options

### Option A: Routed Alert Sink

Implement the smallest production sink behind `FulfillmentAlertSink`, such as a
single HTTPS webhook endpoint configured by environment variables. The sink must
preserve the existing alert record shape, avoid full addresses and letter
bodies, and fail visibly without interrupting successful provider submission
after the worker has already recorded local state.

Minimum acceptance:

- worker startup reports the configured sink type;
- delivery failures are logged as alert delivery errors;
- a test proves an alert record is delivered without sensitive address/body
  fields;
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

Without a completed template or a verified routed sink, alert routing remains a
live-send blocker.
