# Support Operational Outcome Recording

Status: supported for internal operator use. This path records redacted support
outcomes only; it does not call Stripe, call Lob, submit mail, run workers,
change payment behavior, or enable live sends.

Launch-day support can record the result of owner-approved refund,
cancellation/provider-reconciliation, and blocked/manual-review decisions
without editing the database directly and without storing sensitive provider or
customer data.

## Commands

Dry-run is the default:

```bash
snailmail-admin support outcomes record-refund \
  --mail-ref mail_XXXXX \
  --receipt-email <receipt-email> \
  --outcome refunded \
  --reason-code duplicate_charge
```

Apply requires an explicit confirmation:

```bash
snailmail-admin support outcomes record-refund \
  --order-id order_... \
  --outcome refunded \
  --reason-code duplicate_charge \
  --apply \
  --confirm-record-outcome
```

Cancellation/provider reconciliation:

```bash
snailmail-admin support outcomes record-cancellation \
  --submission-id fulfill_... \
  --outcome provider_cannot_cancel \
  --reason-code provider_already_accepted \
  --apply \
  --confirm-record-outcome
```

Blocked/manual review:

```bash
snailmail-admin support outcomes record-manual-review \
  --mail-ref mail_XXXXX \
  --outcome blocked \
  --reason-code policy_review \
  --apply \
  --confirm-record-outcome
```

Each command accepts exactly one lookup key:

- `--mail-ref mail_XXXXX`
- `--order-id order_...`
- `--submission-id fulfill_...`

Mail-reference lookup also accepts `--receipt-email`, `--around RFC3339`, and
`--window DURATION` to narrow ambiguous support cases. If a mail reference is
ambiguous, the command prints redacted candidates and refuses to record.

## Outcome Codes

Refund outcomes:

```text
refunded
refund_pending
refund_denied
refund_not_required
```

Cancellation/provider-reconciliation outcomes:

```text
cancelled_before_provider
provider_cancelled
provider_cannot_cancel
no_provider_mailpiece
provider_mailpiece_exists
reconciled_failed
```

Manual-review outcomes:

```text
blocked
manual_review
released
escalated
```

`--reason-code` is required and must be a support-safe code, not a free-form
customer note. Do not put addresses, letter text, checkout URLs, Stripe IDs,
Lob IDs, secrets, or provider URLs in any flag. The command rejects obvious raw
provider/payment-looking values in reason or idempotency flags.

## Output And Privacy

The command prints internal order/submission/artifact ids, statuses, booleans,
page count, byte count, and support outcome metadata. It does not print:

- full addresses;
- letter body or preview text;
- checkout URLs;
- raw Stripe IDs;
- raw Lob/provider IDs;
- card or bank data;
- secrets;
- provider URLs.

Provider/payment references are represented only as presence booleans such as:

```text
payment_provider_references_present: true
checkout_url_present: true
fulfillment_provider_submission_id_present: true
```

## Idempotency

The command appends a `support_outcome` mail event. Repeating the same command
for the same target, outcome, and reason is idempotent: it reports
`duplicate: true` and does not append a second support event.

Operators may pass a support-safe `--idempotency-key` when tying a record to an
internal support-ticket workflow. The key must not contain provider IDs,
payment IDs, URLs, or secrets.

## Read Surfaces

These existing read-only admin surfaces now include a compact latest support
outcome summary:

```bash
snailmail-admin payments orders support-lookup --mail-ref mail_XXXXX
snailmail-admin payments orders detail --order-id order_...
snailmail-admin payments orders detail --submission-id fulfill_...
```

Example redacted fields:

```text
support_outcome_count: 1
latest_support_outcome_kind: refund
latest_support_outcome: refunded
latest_support_outcome_reason_code: duplicate_charge
latest_support_outcome_created_at: 2026-06-03T12:00:00Z
```

## Non-Goals

- No Stripe refund creation.
- No Stripe payment state reconciliation.
- No Lob provider cancellation.
- No provider submission or worker behavior change.
- No live-send posture change.
- No `/pay` route behavior change.
- No broad customer account or marketing surface.
