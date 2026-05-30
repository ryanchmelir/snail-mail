# Order Attempt Backfill Fly Staging Dry-Run Report - 2026-05-30

## Scope

This report preserves the real Fly staging dry-run checklist output for:

```text
snailmail-admin payments order-attempts backfill --dry-run
```

No `--apply` command was run. TUI/API/payment reads, `/pay/{token}`, checkout
links, payment events, and fulfillment remain legacy-backed.

## Environment

- Run time: `2026-05-30 15:32:19 EDT`
- Report preservation git revision:
  `091bae288a2fced5190a6e00b69c844460de6826`
- Branch used for report preservation:
  `codex/web-checkout-bridge-fly-staging-dry-run`
- Fly app: `snailmail-staging`
- Fly org slug / owner: `stamps-sh`
- Fly region: `iad`
- Public base URL: `https://snailmail-staging.fly.dev`
- Deployed release under test: commit `9c21f4b`, Fly release
  `L4gbaJ933MmgDHgQjjLNJMv8l`
- Fly image:
  `registry.fly.io/snailmail-staging:deployment-01KSX54ATS86ZAFQAXZSGEF2DV`
- Backup source: Fly Managed Postgres backup for `snailmail-staging-pg`
- Backup ID: `backup_1780169032_0613dc5345dbf5d0`
- Database URL: Fly app secret `SNAILMAIL_DATABASE_URL` only; value not
  printed or stored in this report.

Fly app status at run time showed one `api` Machine in `iad`, version `2`,
state `started`, with `1/1` checks passing.

## Command Path

The dry-runs were executed from inside the Fly app's `api` process group:

```text
flyctl ssh console -a snailmail-staging --process-group api
```

The command disabled migrations, fulfillment enablement, and live sends for the
one-off audit process:

```text
SNAILMAIL_RUN_MIGRATIONS=false
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
```

## Limited Smoke Dry-Run

Command:

```text
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run --limit 25"'
```

Exit code: `0`

Output:

```text
mode: dry-run
payment_intents_scanned: 0
groups_scanned: 0
orders_existing: 0
orders_to_create: 0
orders_created: 0
orders_to_update: 0
orders_updated: 0
attempts_existing: 0
attempts_to_create: 0
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

Fly printed a post-command warning about an unavailable metrics token:

```text
Warning: Metrics token unavailable: context canceled
```

No secret values, database URLs, or credentials were printed.

## Full Dry-Run

Command:

```text
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run"'
```

Exit code: `0`

Output:

```text
mode: dry-run
payment_intents_scanned: 0
groups_scanned: 0
orders_existing: 0
orders_to_create: 0
orders_created: 0
orders_to_update: 0
orders_updated: 0
attempts_existing: 0
attempts_to_create: 0
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

Fly printed the same post-command metrics warning. No secret values, database
URLs, or credentials were printed.

## Interpretation

- The limited and full dry-runs both completed successfully.
- The staging database currently has no legacy `payment_intents` rows to
  backfill.
- Dry-run mode made no writes: all created/updated counters are `0`.
- No warning or error issues were reported by the backfill command.
- The only warning observed came from `flyctl` metrics cleanup after the admin
  command output; it was not an application backfill issue.

## Apply Decision

`--apply` was not run.

This report is ready for review. If staging later receives legacy payment data
before apply is approved, rerun the full dry-run against the exact staging
target and preserve a new report before considering any apply.

## Read-Model Guardrail

This slice intentionally preserves the existing runtime boundary:

- TUI payment status still reads legacy `payment_intents`.
- `/pay/{token}` still resolves through legacy checkout-link/payment-intent
  state.
- Stripe webhook ingestion still updates legacy rows and dual-writes
  order/attempt state.
- Fulfillment remains keyed to the existing legacy payment flow.
