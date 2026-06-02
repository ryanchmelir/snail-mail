# Fulfillment Support Cancel Before Submission

Status: supported for internal operator use. Live sends remain disabled unless a
separate approval record explicitly enables them.

Support can stop one paid order before it reaches a fulfillment provider without
editing the database directly. This path is for pre-provider cancellation only:
it does not refund payment, cancel a Lob mailpiece, run a worker, start the
worker loop, or inspect a broad queue.

## Command

Dry-run is the default and should be run first:

```bash
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
snailmail-admin fulfillment submissions cancel-before-submission \
  --order-id order_...
```

The command also accepts the internal fulfillment submission id:

```bash
snailmail-admin fulfillment submissions cancel-before-submission \
  --submission-id fulfill_...
```

Apply requires an explicit confirmation:

```bash
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
snailmail-admin fulfillment submissions cancel-before-submission \
  --submission-id fulfill_... \
  --apply \
  --confirm-pre-provider-cancel
```

Use exactly one of `--order-id` or `--submission-id`. The public `mail_...`
lookup bridge is intentionally future work.

## Required Safe State

Apply succeeds only when the target resolves to one paid order and one
fulfillment submission that is:

- `pending`;
- unleased;
- missing a provider submission id;
- tied to the paid order, paid attempt, payment intent, and rendered artifact.

Apply updates local state only:

```text
fulfillment_submission_status: cancelled
fulfillment_failure_code: support_pre_submission_cancelled
letter_state: cancelled
mail_order_status: paid
```

The paid order remains paid. Refund or customer-credit decisions need a
separate support/payment policy path.

## Refusal States

The command refuses to apply when:

- no fulfillment submission exists for the paid order;
- the submission is leased by a worker;
- a provider submission id is present;
- the submission is `submitted`, `accepted`, or `mailed`;
- the submission is `submission_unknown` and still requires provider
  reconciliation;
- the submission is already failed, retry-exhausted, or cancelled by another
  path.

A duplicate apply after this command already cancelled the submission is
idempotent: it reports `already_cancelled: true` and does not add another mail
event.

## Output And Privacy

The command prints internal order/submission/artifact ids, booleans, statuses,
failure code, a failure-message-present boolean, and issue codes. It does not
print:

- full addresses;
- letter body or preview text;
- checkout URLs;
- raw provider submission ids;
- raw failure messages;
- raw payment provider references.

Provider IDs are represented only by
`fulfillment_provider_submission_id_present: true|false`.

## Evidence For Support

After a successful apply, support should record:

```text
fulfillment_cancel_before_submission=true
mode: apply
applied: true
mail_order_id: order_...
fulfillment_submission_id: fulfill_...
fulfillment_submission_status: cancelled
fulfillment_provider_submission_id_present: false
fulfillment_failure_code: support_pre_submission_cancelled
letter_state: cancelled
cancel_issue_count: 0
```

The local mail event trail also records the letter transition to `cancelled`.
Workers do not claim terminal `cancelled` fulfillment submissions.

## Non-Goals

- No TUI support surface.
- No Web Checkout `mail_...` lookup bridge yet.
- No payment refund/cancel behavior.
- No Lob provider cancellation after submission.
- No live-send guard changes.
- No worker loop enablement.
