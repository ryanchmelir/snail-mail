# Fulfillment Unknown Recovery

`submission_unknown` means a submit request may have reached the provider, but
the app could not safely observe the outcome. The recovery policy is
provider-reconciliation-first: never auto-retry unknown submissions from the
worker.

## App Boundary

`FulfillmentService.RecoverUnknownSubmission` is the smallest recovery boundary
for this slice. It is intended for a future admin or command-line surface after
an operator has reconciled the provider outcome outside the TUI.

Supported actions:

- `retry`: move a `submission_unknown` row back to `pending` only when it has no
  provider submission id. This represents a reconciled finding that no provider
  mailpiece exists for the original idempotency key.
- `mark_failed`: mark the submission failed with a reconciliation message when
  the operator has proven the submission should not be retried.

The boundary does not call Lob, query a provider dashboard, or submit mail. It
only updates local app state after reconciliation has already happened.

## Non-Goals

- No TUI behavior in this slice.
- No live-send behavior changes.
- No provider-specific reconciliation API client.
- No retry exhaustion or alerting policy.
