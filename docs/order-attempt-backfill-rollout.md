# Order Attempt Backfill Rollout Checklist

This checklist is for staging and operator rollout of:

```text
snailmail-admin payments order-attempts backfill --dry-run
```

The command audits historical `payment_intents` and, only with `--apply`,
creates or repairs matching `mail_orders` and `payment_attempts`. It does not
flip TUI/API reads, `/pay/{token}` lookup, checkout links, payment events, or
fulfillment to the new tables.

## Preconditions

- Run from a build that includes the order/attempt schema, forward dual-write,
  and the backfill admin command.
- Confirm migrations are applied through
  `migrations/0015_mail_orders_payment_attempts.sql`.
- Run against staging first, preferably from a recent production-like database
  copy or snapshot.
- For the minimum staging target, environment contract, and run-record template,
  use `docs/staging-release-foundation.md`.
- Capture the git revision, environment name, database snapshot/backup ID, and
  command output for the rollout record.
- Use the same application configuration that normal staging operators use for
  Postgres access. Do not run against memory storage for a staging audit.
- Keep this as a checkout-data operation only. Do not deploy read-model flips,
  account pages, fulfillment changes, or marketing web surfaces in the same
  rollout.

## Dry-Run Steps

1. Run a small smoke audit:

   ```text
   snailmail-admin payments order-attempts backfill --dry-run --limit 25
   ```

2. If the limited report has no stop-the-line issue, run the full audit:

   ```text
   snailmail-admin payments order-attempts backfill --dry-run
   ```

3. Save the full output before deciding whether `--apply` is allowed.

4. If staging traffic is active, rerun the full dry-run immediately before
   `--apply` and use the second report as the apply baseline.

## Report Interpretation

The report is intentionally count-first so an operator can see what would
change before writes happen.

- `mode` must be `dry-run` for audit-only runs.
- `payment_intents_scanned` is the number of legacy payment rows inspected.
- `groups_scanned` is the number of user/letter/artifact groups. Each group
  maps to one expected `mail_orders` row.
- `orders_existing` means an order already exists from forward dual-write or a
  previous backfill.
- `orders_to_create` means a historical group has no order yet.
- `orders_to_update` means the order rollup would be repaired, usually
  `current_attempt_id`, `paid_attempt_id`, or payment status.
- `attempts_existing` means a payment attempt was found by idempotency key or
  provider reference.
- `attempts_to_create` means a legacy payment row needs a matching
  `payment_attempts` row.
- `attempts_to_update` means provider references, expiry, status, or
  supersession would be repaired.
- `orders_created`, `orders_updated`, `attempts_created`, and
  `attempts_updated` must be `0` in dry-run mode.
- `issues` counts the audit table rows printed below the summary.

Nonzero `orders_to_create`, `orders_to_update`, `attempts_to_create`, or
`attempts_to_update` can be normal on the first historical run. The key is that
the counts match the expected backlog and there are no unresolved error issues.

## When `--apply` Is Allowed

Only run apply after all of these are true:

- The latest full dry-run was captured and reviewed.
- The latest full dry-run has no `error` severity issues.
- Any `warn` severity issue is understood, documented, and accepted by the
  checkout owner before applying.
- The scanned row and group counts are plausible for the target environment.
- Dry-run created/updated counters are all zero.
- A database backup or restorable snapshot exists.
- The apply run will use the same build, environment, and database target as
  the reviewed dry-run.

Apply command:

```text
snailmail-admin payments order-attempts backfill --apply
```

The apply path performs its own dry-run preflight and refuses to write if that
preflight finds an `error` issue. If apply exits nonzero, stop and preserve the
report.

## Stop-The-Line Mismatches

Stop the rollout and investigate before applying if any report row has
`SEVERITY=error`, especially these codes:

- `invalid_payment_intent`: a legacy row failed domain validation.
- `order_snapshot_mismatch`: rows grouped under one user/letter/artifact do not
  share the same amount, currency, artifact hash, or page count.
- `ambiguous_paid_attempts`: more than one paid legacy payment row exists for
  one order group.
- `mail_order_mismatch`: an existing order conflicts with the legacy payment
  snapshot.
- `payment_attempt_mismatch`: an existing attempt conflicts with the legacy
  payment snapshot.
- `provider_reference_mismatch`: existing attempt provider references conflict
  with legacy Stripe references.
- `attempt_status_mismatch`: existing attempt status cannot be safely
  reconciled from the legacy payment row.
- `mail_order_paid_attempt_mismatch`: an existing order points at a different
  paid attempt than the legacy rollup.

Also stop if:

- The command exits nonzero.
- Dry-run mode reports any created or updated rows.
- `payment_intents_scanned` or `groups_scanned` is unexpectedly zero or far
  outside the known staging data shape.
- Counts change materially between repeated dry-runs without a known traffic or
  data reason.
- Operators cannot identify which database/environment produced the report.

Warnings are not automatic blockers, but they require written review. The
current known warning is `attempt_number_mismatch`, which means an existing
attempt number differs from legacy chronological order.

## Post-Apply Checks

1. Save the apply report.

2. Rerun dry-run:

   ```text
   snailmail-admin payments order-attempts backfill --dry-run
   ```

3. Expected post-apply result:

   - `orders_to_create: 0`
   - `orders_to_update: 0`
   - `attempts_to_create: 0`
   - `attempts_to_update: 0`
   - `issues: 0`, unless a reviewed warning was intentionally accepted

4. Confirm normal checkout behavior is unchanged:

   - TUI payment status still reads legacy `payment_intents`.
   - `/pay/{token}` still resolves through legacy checkout-link/payment-intent
     state.
   - Stripe webhook ingestion still updates legacy rows and dual-writes
     order/attempt state.
   - Fulfillment remains keyed to the existing legacy payment flow.

## Rollback Posture

Dry-run has no rollback because it does not write.

If apply creates unexpected order/attempt records, do not flip read models.
The current runtime still reads legacy payment data, so the safest immediate
rollback is to leave the new rows unused while the team investigates. Use the
captured database snapshot for full restore only if the mismatch affects other
data or blocks continued staging use.
