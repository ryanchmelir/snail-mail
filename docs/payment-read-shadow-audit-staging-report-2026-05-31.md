# Payment Read Shadow Audit Staging Report - 2026-05-31

## Scope

This report preserves the real Fly staging shadow parity audit output for:

```text
snailmail-admin payments order-attempts parity
```

The audit compared served legacy `payment_intents` payment reads with shadow
`MailOrder` / `PaymentAttempt` reads. It was run in read-only mode only.

No `--apply` command was run. `SNAILMAIL_PAYMENT_READ_MODEL` was not flipped in
staging or production. `/pay` runtime behavior was not changed. Fulfillment and
live sends remained disabled.

## Environment

- Run time: `2026-05-31 03:05:02 UTC`
- Local time: `2026-05-30 23:05:02 EDT`
- Report preservation branch:
  `codex/web-checkout-bridge-staging-shadow-parity-success`
- Local main baseline under review:
  `b8e159e971f6d33e0e457a31a9da56b962f5c8f0`
- Fly app: `snailmail-staging`
- Fly org slug / owner: `stamps-sh`
- Fly region: `iad`
- Public base URL: `https://snailmail-staging.fly.dev`
- Health check: `curl -fsS https://snailmail-staging.fly.dev/healthz` returned
  `ok`
- Current Fly release version: `11`
- Current Fly release ID: `DD1znLMGG6J1jF9aglwQAlR7Y`
- Machine metadata release ID: `rel_jomlzq5lpkg8z1gn`
- Fly image:
  `registry.fly.io/snailmail-staging:deployment-01KSXVZ8116MVBG2CHXJWJMG2J`
- API process group: machine version `11`, `iad`, `started`, `1/1` checks
  passing
- SSHD process group: machine version `11`, `iad`, `started`, `1/1` checks
  passing
- Backup source: Fly Managed Postgres backup for `snailmail-staging-pg`
- Backup ID: `backup_1780196290_d31494620d2df508`
- Backup type/status: `incr`, `completed`
- Backup window: `2026-05-31T02:58:11Z` to `2026-05-31T02:58:14Z`
- Staging runtime read model: `SNAILMAIL_PAYMENT_READ_MODEL` was not present in
  the Fly machine env shown by `flyctl status --json`; the audit process set it
  to `legacy` explicitly for the one-off command.

No secret values, database URLs, invite codes, checkout tokens, raw Stripe URLs,
addresses, or letter contents are recorded in this report.

## Command Availability Check

Command:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && ./snailmail-admin payments order-attempts --help"'
```

Exit code: `0`

Output:

```text
Connecting to fdaa:79:551:a7b:7cf:ebbf:dc83:2...
usage:
  snailmail-admin payments order-attempts backfill [--dry-run|--apply] [--limit N]
  snailmail-admin payments order-attempts parity [--limit N]
default mode is dry-run; pass --apply only after reviewing the report
parity mode is read-only; it compares legacy reads with order/attempt shadow reads
```

## Limited Shadow Audit

Command:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_PAYMENT_READ_MODEL=legacy SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity --limit 25"'
```

Exit code: `0`

Output:

```text
Connecting to fdaa:79:551:a7b:7cf:ebbf:dc83:2...
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 3
users_scanned: 2
payment_views_compared: 3
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Full Shadow Audit

Command:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_PAYMENT_READ_MODEL=legacy SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Exit code: `0`

Output:

```text
Connecting to fdaa:79:551:a7b:7cf:ebbf:dc83:2...
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 3
users_scanned: 2
payment_views_compared: 3
latest_open_compared: 2
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Interpretation

- The limited and full audits both completed successfully.
- The full staging audit scanned `3` legacy payment intent rows across `2`
  users.
- Legacy and order/attempt reads matched for all audited payment views and
  latest-open lookups.
- No mismatch rows were reported.
- The command output confirms read-only posture: no read-model flip, no checkout
  link creation, no checkout link expiry writes, no apply path, and no raw
  checkout URLs printed.

## Guardrail Confirmation

- `SNAILMAIL_PAYMENT_READ_MODEL` was not flipped in staging or production.
- The one-off audit command explicitly used `SNAILMAIL_PAYMENT_READ_MODEL=legacy`.
- No `--apply` command was run.
- No `/pay` behavior was changed.
- No fulfillment or live-send action was run.
- No secrets, database URLs, invite codes, checkout tokens, raw Stripe URLs,
  addresses, or letter contents were stored in this report.

## Next Step

This report satisfies the staging shadow-mode evidence requirement for the
current staging data set: zero mismatches on both limited and full audits. Any
future runtime read-model flip should still require an explicit reviewed flip
decision and rollback plan.
