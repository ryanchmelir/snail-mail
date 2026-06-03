# Fulfillment Worker Operations

This note defines the first operational policy for `cmd/snailmail-worker`.
Fulfillment still runs through `app.FulfillmentService` and provider adapters;
the worker is only a claimant and scheduler.

## Worker Cadence

`cmd/snailmail-worker` preserves one-shot mode by default. A one-shot run opens
the configured store, validates provider submit config, processes one batch,
logs the outcome, and exits:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=true go run ./cmd/snailmail-worker
```

### Lob Test-Mode Worker Override

Staging can exercise the worker submission path against Lob test mode without
turning on production fulfillment. This override is one-shot only and is meant
for already-queued pending Lob test submissions:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED=true \
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
SNAILMAIL_FULFILLMENT_WORKER_LIMIT=1 \
LOB_API_KEY=test_... \
go run ./cmd/snailmail-worker
```

The override fails closed unless all of these are true:

- `SNAILMAIL_FULFILLMENT_PROVIDER=lob`
- `LOB_API_KEY` begins with `test_`
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`
- `SNAILMAIL_FULFILLMENT_WORKER_LOOP=false`

It does not allow `live_...` Lob keys and does not bypass the Lob adapter's
live-send guard. It also does not queue orders; operators must still create
pending submissions through the explicit one-order queue command.

Loop mode is opt-in:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=true \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true \
go run ./cmd/snailmail-worker
```

Loop mode runs a worker pass immediately, then waits between passes until the
process receives `SIGINT`, `SIGTERM`, or its context is canceled. Shutdown is
graceful: the worker finishes the current `RunOnce` call, returns from the wait,
logs the loop stop summary, and exits.

Loop defaults:

```text
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS=60
SNAILMAIL_FULFILLMENT_WORKER_LOOP_JITTER_SECONDS=0
SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_BASE_SECONDS=60
SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_MAX_SECONDS=300
SNAILMAIL_FULFILLMENT_ALERT_SUBMIT_ERROR_RUNS=3
```

Successful or empty runs wait `SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS`
plus optional jitter before the next pass. Worker-run errors wait with
exponential process-level backoff starting at
`SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_BASE_SECONDS` and capped at
`SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_MAX_SECONDS`. This process-level
backoff is separate from per-submission retry scheduling.

## Lease Policy

- Before claiming rows, a worker validates provider submit config when the
  provider implements `FulfillmentSubmitConfigValidator`. Lob return config
  errors and live-send guard failures stop the worker without leasing rows.
- Workers claim due `pending` fulfillment submissions for the configured
  provider before submitting them. A Lob worker does not lease fake-provider
  rows, and a fake worker does not lease Lob rows.
- A claim writes `lease_owner` and `lease_expires_at` in storage.
- Memory storage uses its process lock; Postgres uses an atomic
  `FOR UPDATE SKIP LOCKED` claim/update query.
- A second worker cannot claim a leased submission until the lease expires.
- Successful provider submission, terminal failure, or `submission_unknown`
  clears the lease.

## Retry Policy

`pending` submissions are retryable when a worker-level or preflight error
occurs before a provider submission is known to have happened.

Defaults:

```text
SNAILMAIL_FULFILLMENT_LEASE_SECONDS=120
SNAILMAIL_FULFILLMENT_RETRY_BASE_SECONDS=60
SNAILMAIL_FULFILLMENT_RETRY_MAX_SECONDS=3600
SNAILMAIL_FULFILLMENT_RETRY_MAX_ATTEMPTS=6
```

Retries use exponential backoff capped at the configured max delay. The next
attempt time is stored on the submission, so multiple workers share the same
schedule.

`attempt_count` is the count of claimed worker submission attempts. It is
recorded after provider config validation and lease acquisition, before the app
submission flow begins. Retry scheduling does not increment it a second time,
and provider webhooks do not change it.

When `attempt_count` reaches `SNAILMAIL_FULFILLMENT_RETRY_MAX_ATTEMPTS`, the
worker moves the submission to `retry_exhausted` instead of scheduling another
automatic attempt. This is operator escalation, not terminal failure: the letter
stays queued, the active fulfillment submission remains unique for that letter,
and workers no longer claim it until an operator releases it.

Use:

```bash
go run ./cmd/snailmail-admin fulfillment submissions detail --submission-id fulfill_...
go run ./cmd/snailmail-admin fulfillment submissions inspect-provider --submission-id fulfill_...
go run ./cmd/snailmail-admin fulfillment submissions release-retry \
  --submission-id fulfill_... \
  --confirm-operator-reviewed \
  --message "operator fixed provider/config issue"
```

Only release a `retry_exhausted` row after the repeated failure cause is
understood and remediated. If provider inspection finds a provider mailpiece,
do not release it for retry.

## `submission_unknown` Recovery

`submission_unknown` is provider-reconciliation-first.

The worker does not automatically retry `submission_unknown` because the
previous request may have reached the provider even though our process could
not observe the result. Recovery should first reconcile by provider
idempotency key, provider API, or a provider webhook.

The first app-layer recovery boundary is
`FulfillmentService.RecoverUnknownSubmission`. It does not call providers. After
external reconciliation, an operator-facing command can use it to either:

- move an unknown submission with no provider submission id back to `pending`
  for a deliberate retry
- mark the submission `failed` with a reconciliation message

`cmd/snailmail-admin fulfillment unknown release-retry` requires
`--confirm-no-provider-mail` before it can move a row back to `pending`.

See `docs/fulfillment-unknown-recovery.md` for the design note and non-goals.

## Provider Inspection

`FulfillmentService.InspectProviderSubmission` gives admin tooling a read-only
provider inspection boundary before recovery. The fake provider reports local
fake state. The Lob adapter supports:

- `GET /v1/letters/{id}` when `provider_submission_id` is known
- `GET /v1/letters` with metadata filters when the local row has no provider id

These inspection calls do not submit mail and do not require
`SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`. Recovery still requires the explicit
admin confirmation flags described above.

## Observability

`FulfillmentWorkerOptions.Observer` accepts a
`FulfillmentWorkerObserver`. Each `RunOnce` emits one structured observation
with owner, started/finished timestamps, duration, result counters, and any
fatal error string.

`FulfillmentAlertSink` is the alert delivery boundary. Structured log delivery
remains the default in `cmd/snailmail-worker`. A routed HTTPS webhook sink is
available with `SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook` and
`SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL`; webhook mode keeps the structured log
sink and also posts redacted alert records to the configured HTTPS endpoint.
Later sinks can implement Slack, PagerDuty, or email without changing provider
adapters or TUI code. Alert records include source, owner, code, severity,
count, consecutive-run count when relevant, timestamps, and message.

The worker result counters include:

- `claimed`, `submitted`, `retry_scheduled`, `unknown`, `failed`, and `skipped`
- `retry_exhausted` for submissions moved to operator review after max attempts
- `lease_conflicts` for rows claimed earlier but no longer owned by this worker
- `submit_errors` for submission attempts that returned an error before the row
  reached a clean submitted state

`cmd/snailmail-worker` logs these fields in a stable key/value-shaped line.
It also logs alert lines with stable key/value-shaped `source`, `owner`,
`code`, `severity`, `count`, `consecutive_runs`, timestamps, and `message`.
Webhook payloads preserve the same alert record shape as JSON fields and redact
known secret, address, and multiline detail patterns before delivery.

Webhook alert env:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=log
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
```

`SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook` requires an HTTPS URL. Delivery
failures are logged as `fulfillment alert delivery error=...`; they do not undo
already-recorded fulfillment state.

For Fly staging, the first configured HTTPS target is the existing API app:

```text
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=https://snailmail-staging.fly.dev/internal/fulfillment-alerts/staging-sink
```

The route requires `SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN` as a Bearer
token and logs only alert metadata. Smoke it without enabling fulfillment,
live sends, or the worker loop:

```bash
snailmail-admin fulfillment alerts webhook-smoke --confirm-alert-smoke
```

Alert routing policy:

- Page on `fulfillment_retry_exhausted`; an operator must inspect and release
  or manually remediate the row.
- Page on `fulfillment_submission_unknown`; provider reconciliation is required
  before retry.
- Warn on per-run `fulfillment_submit_errors`; watch for provider/config
  degradation before rows exhaust retries.
- Page on `fulfillment_repeated_submit_errors` when
  `SNAILMAIL_FULFILLMENT_ALERT_SUBMIT_ERROR_RUNS` consecutive loop passes have
  submit errors.
- Warn on `fulfillment_lease_conflicts`; this can indicate worker
  contention or expired leases.
- Page on `fulfillment_worker_error`; the worker run failed before completing
  normal processing. In loop mode the process backs off and retries unless it
  is shutting down.

Operator alert runbook:

1. For `fulfillment_retry_exhausted`, run `fulfillment submissions detail`,
   then `fulfillment submissions inspect-provider`; release only after the
   repeated failure cause is fixed and no provider mailpiece exists.
2. For `fulfillment_submission_unknown`, run provider inspection first. Do not
   retry until reconciliation proves no provider mailpiece exists.
3. For `fulfillment_repeated_submit_errors`, inspect recent worker logs for
   provider/config errors, then list `pending` and `retry_exhausted`
   submissions to confirm whether rows are backing up.
4. For `fulfillment_worker_error`, inspect the error string. Configuration and
   live-send guard failures should be fixed before restarting or leaving loop
   mode active.
5. For `fulfillment_lease_conflicts`, confirm worker count, lease duration,
   database latency, and whether workers are being restarted mid-submit.

## Live Send Safety

The worker still requires:

- `SNAILMAIL_FULFILLMENT_ENABLED=true`
- Lob provider config validation before claiming work
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` before live Lob keys can submit mail

Provider-specific request construction remains inside provider adapters.

For Lob test-mode request/response verification, use:

```bash
go run ./cmd/snailmail-admin fulfillment lob verify-test-submit \
  --confirm-lob-test-mode
```

That command is not a worker path: it rejects live keys, sends only synthetic
test-mode data, and does not claim queued fulfillment rows. See
`docs/lob-test-mode-fulfillment-verification.md`.
