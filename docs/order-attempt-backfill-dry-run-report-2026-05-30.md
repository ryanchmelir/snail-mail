# Order Attempt Backfill Dry-Run Report - 2026-05-30

## Scope

This report preserves the dry-run checklist output for:

```text
snailmail-admin payments order-attempts backfill --dry-run
```

No `--apply` command was run. TUI/API/payment reads, `/pay/{token}`, checkout
links, payment events, and fulfillment remain legacy-backed.

## Environment

- Run time: `2026-05-30 00:02:59 EDT`
- Git revision: `8acf7004aeb71d56e0d61224b1f0d13a63ae12fc`
- Branch used for report preservation:
  `codex/web-checkout-bridge-backfill-dry-run`
- Target: local disposable Postgres smoke-test database used as
  staging-like data
- Container: `snail-mail-postgres-1`
- Image: `postgres:16`
- Status at run time: healthy
- Database URL: `postgres://snailmail:***@localhost:54329/snailmail?sslmode=disable`
- Snapshot/backup ID: not applicable for this dry-run-only local target

This was not a live staging or production apply run. Treat it as an operability
report against staging-like Postgres data, not as approval to flip read models.

## Limited Smoke Dry-Run

Command:

```text
SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL='postgres://snailmail:***@localhost:54329/snailmail?sslmode=disable' \
go run ./cmd/snailmail-admin payments order-attempts backfill --dry-run --limit 25
```

Exit code: `0`

Output:

```text
mode: dry-run
payment_intents_scanned: 5
groups_scanned: 5
orders_existing: 1
orders_to_create: 4
orders_created: 0
orders_to_update: 4
orders_updated: 0
attempts_existing: 1
attempts_to_create: 4
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

## Full Dry-Run

Command:

```text
SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL='postgres://snailmail:***@localhost:54329/snailmail?sslmode=disable' \
go run ./cmd/snailmail-admin payments order-attempts backfill --dry-run
```

Exit code: `0`

Output:

```text
mode: dry-run
payment_intents_scanned: 5
groups_scanned: 5
orders_existing: 1
orders_to_create: 4
orders_created: 0
orders_to_update: 4
orders_updated: 0
attempts_existing: 1
attempts_to_create: 4
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

## Interpretation

- The dry-run command succeeded in both limited and full modes.
- Dry-run mode made no writes: all created/updated counters are `0`.
- No stop-the-line mismatch codes were reported.
- The target contains five legacy payment-intent groups. One already has a
  corresponding order/attempt record, and four historical groups would be
  backfilled on apply.
- Four order rollups would be set during apply for the newly created historical
  orders.

## Apply Decision

`--apply` was not run.

This report is reviewable for command behavior and expected report shape. A
live staging apply should still require:

- a fresh full dry-run against the exact staging database target;
- a captured staging backup or restorable snapshot ID;
- review acceptance of the full dry-run report;
- no `error` severity issues in the report; and
- no read-model flip in the same rollout.

## Read-Model Guardrail

This slice intentionally preserves the existing runtime boundary:

- TUI payment status still reads legacy `payment_intents`.
- `/pay/{token}` still resolves through legacy checkout-link/payment-intent
  state.
- Stripe webhook ingestion still updates legacy rows and dual-writes
  order/attempt state.
- Fulfillment remains keyed to the existing legacy payment flow.
