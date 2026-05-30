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
```

Retries use exponential backoff capped at the configured max delay. The next
attempt time is stored on the submission, so multiple workers share the same
schedule.

`attempt_count` is the count of claimed worker submission attempts. It is
recorded after provider config validation and lease acquisition, before the app
submission flow begins. Retry scheduling does not increment it a second time,
and provider webhooks do not change it. The worker currently defines delay
backoff only; retry exhaustion and alerting are reserved for a later operations
slice.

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
- `lease_conflicts` for rows claimed earlier but no longer owned by this worker
- `submit_errors` for submission attempts that returned an error before the row
  reached a clean submitted state

`cmd/snailmail-worker` logs these fields in a stable key/value-shaped line.
Alerting should watch for nonzero `unknown`, repeated `lease_conflicts`,
repeated `submit_errors`, and `pending` rows whose `next_attempt_at` is overdue.
Retry exhaustion is still a later policy slice.

## Live Send Safety

The worker still requires:

- `SNAILMAIL_FULFILLMENT_ENABLED=true`
- Lob provider config validation before claiming work
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` before live Lob keys can submit mail

Provider-specific request construction remains inside provider adapters.
