# Fulfillment Unknown Recovery

`submission_unknown` means a submit request may have reached the provider, but
the app could not safely observe the outcome. The recovery policy is
provider-reconciliation-first: never auto-retry unknown submissions from the
worker.

## App Boundary

`FulfillmentService.RecoverUnknownSubmission` is the app recovery boundary.
`cmd/snailmail-admin` is the first operator-facing surface on top of it, after
an operator has reconciled the provider outcome outside the TUI.

Supported actions:

- `retry`: move a `submission_unknown` row back to `pending` only when it has no
  provider submission id. This represents a reconciled finding that no provider
  mailpiece exists for the original idempotency key.
- `mark_failed`: mark the submission failed with a reconciliation message when
  the operator has proven the submission should not be retried.

The boundary does not call Lob, query a provider dashboard, or submit mail. It
only updates local app state after reconciliation has already happened.

## Admin Commands

List unknown submissions:

```bash
go run ./cmd/snailmail-admin fulfillment unknown list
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

The admin command opens the configured `SNAILMAIL_STORAGE` store and does not
load fulfillment provider credentials.

## Non-Goals

- No TUI behavior in this slice.
- No live-send behavior changes.
- No provider-specific reconciliation API client.
- No retry exhaustion or alerting policy.
