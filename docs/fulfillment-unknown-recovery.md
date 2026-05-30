# Fulfillment Unknown Recovery

`submission_unknown` means a submit request may have reached the provider, but
the app could not safely observe the outcome. The recovery policy is
provider-reconciliation-first: never auto-retry unknown submissions from the
worker.

## App Boundary

`FulfillmentService.InspectProviderSubmission` is the app inspection boundary.
Lob inspection is read-only: it retrieves a letter by provider submission id
when present, or lists letters by the fulfillment metadata written at submit
time (`letter_id`, `user_id`, and `rendered_artifact_id`) when the local row has
no provider submission id. This follows Lob's Letters API support for retrieving
one letter and listing letters with metadata filters:
`https://docs.lob.com/`.

`FulfillmentService.RecoverUnknownSubmission` is the app recovery boundary.
`cmd/snailmail-admin` is the operator-facing surface on top of these app
boundaries, after an operator has reconciled the provider outcome outside the
TUI.

Supported actions:

- `retry`: move a `submission_unknown` row back to `pending` only when it has no
  provider submission id. This represents a reconciled finding that no provider
  mailpiece exists for the original idempotency key.
- `mark_failed`: mark the submission failed with a reconciliation message when
  the operator has proven the submission should not be retried.

The boundary does not call Lob, query a provider dashboard, or submit mail. It
only updates local app state after reconciliation has already happened.

## Admin Commands

List local submissions that need attention:

```bash
go run ./cmd/snailmail-admin fulfillment submissions list
go run ./cmd/snailmail-admin fulfillment unknown list
```

Inspect local detail before touching recovery:

```bash
go run ./cmd/snailmail-admin fulfillment submissions detail \
  --submission-id fulfill_...
```

Inspect provider state before recovery. For Lob, this performs read-only API
calls and does not require `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`:

```bash
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
LOB_API_KEY=test_... \
go run ./cmd/snailmail-admin fulfillment submissions inspect-provider \
  --submission-id fulfill_...
```

Release an unknown submission for a later worker retry only after provider
reconciliation proves no mailpiece exists:

```bash
go run ./cmd/snailmail-admin fulfillment unknown release-retry \
  --submission-id fulfill_... \
  --confirm-no-provider-mail
```

Mark an unknown submission failed after reconciliation proves it should stop:

```bash
go run ./cmd/snailmail-admin fulfillment unknown mark-failed \
  --submission-id fulfill_... \
  --message "provider reconciliation found no safe retry" \
  --confirm-reconciled
```

The recovery commands open the configured `SNAILMAIL_STORAGE` store. The
provider inspection command also loads `SNAILMAIL_FULFILLMENT_PROVIDER` and the
provider's read credentials. Fake remains the default provider.

## Retry Exhaustion

`retry_exhausted` means a `pending` submission reached
`SNAILMAIL_FULFILLMENT_RETRY_MAX_ATTEMPTS`. The worker stops claiming it and
emits a `fulfillment_retry_exhausted` alert. This is an operator-escalation
state rather than a terminal fulfillment failure.

After reviewing the local detail and provider state, release it for another
worker attempt only when the repeated failure cause has been fixed:

```bash
go run ./cmd/snailmail-admin fulfillment submissions release-retry \
  --submission-id fulfill_... \
  --confirm-operator-reviewed \
  --message "operator fixed provider/config issue"
```

If provider inspection finds a provider mailpiece, do not release the row for
retry. Wait for provider webhooks or handle it through manual remediation.

## Runbook

1. Run `fulfillment submissions list` and find rows with
   `submission_unknown`, `retry_exhausted`, overdue `pending`, or `failed`.
2. Run `fulfillment submissions detail --submission-id ...` and read
   `operator_note`, `failure_code`, `next_attempt_at`, and lease fields.
3. For Lob rows, run `fulfillment submissions inspect-provider --submission-id
   ...` with a Lob test key or production read credentials.
4. If provider inspection finds a Lob letter, do not `release-retry`; wait for a
   webhook or use `mark-failed` only after reconciliation proves the local row
   should stop.
5. If provider inspection and external reconciliation prove no provider
   mailpiece exists, use `fulfillment unknown release-retry --confirm-no-provider-mail`.
6. If the submission must stop, use `fulfillment unknown mark-failed
   --confirm-reconciled --message ...`.
7. If a `retry_exhausted` row has no provider mailpiece and the repeated failure
   cause is fixed, use `fulfillment submissions release-retry
   --confirm-operator-reviewed`.
8. When worker loop mode emits `fulfillment_repeated_submit_errors`, inspect
   worker logs and pending/exhausted rows before releasing anything. Repeated
   submit errors usually mean a provider, network, data, or configuration
   problem is still active.

## Non-Goals

- No TUI behavior in this slice.
- No live-send behavior changes.
- No delivered Slack, PagerDuty, or email alerts yet; the current sink is
  structured log delivery behind an app alert interface.
