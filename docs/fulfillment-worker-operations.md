# Fulfillment Worker Operations

This note defines the first operational policy for `cmd/snailmail-worker`.
Fulfillment still runs through `app.FulfillmentService` and provider adapters;
the worker is only a claimant and scheduler.

## Lease Policy

- Before claiming rows, a worker validates provider submit config when the
  provider implements `FulfillmentSubmitConfigValidator`. Lob return config
  errors and live-send guard failures stop the worker without leasing rows.
- Workers claim due `pending` fulfillment submissions before submitting them.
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

The worker result counters include:

- `claimed`, `submitted`, `retry_scheduled`, `unknown`, `failed`, and `skipped`
- `retry_exhausted` for submissions moved to operator review after max attempts
- `lease_conflicts` for rows claimed earlier but no longer owned by this worker
- `submit_errors` for submission attempts that returned an error before the row
  reached a clean submitted state

`cmd/snailmail-worker` logs these fields in a stable key/value-shaped line.
It also logs alert lines with `code`, `severity`, `count`, and `message`.

Alert routing policy:

- Page on `fulfillment_retry_exhausted`; an operator must inspect and release
  or manually remediate the row.
- Page on `fulfillment_submission_unknown`; provider reconciliation is required
  before retry.
- Warn on repeated `fulfillment_submit_errors`; watch for provider/config
  degradation before rows exhaust retries.
- Warn on repeated `fulfillment_lease_conflicts`; this can indicate worker
  contention or expired leases.
- Page on `fulfillment_worker_error`; the worker run failed before completing
  normal processing.

## Live Send Safety

The worker still requires:

- `SNAILMAIL_FULFILLMENT_ENABLED=true`
- Lob provider config validation before claiming work
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` before live Lob keys can submit mail

Provider-specific request construction remains inside provider adapters.
