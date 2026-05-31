# Payment Read Shadow Audit Staging Runbook - 2026-05-31

Status: staging evidence path only. This runbook does not approve a payment
read-model flip.

## Purpose

After Platform deploys current `main` to Fly staging, run the read-only shadow
audit to compare:

- served legacy `payment_intents` payment reads; and
- shadow `MailOrder` / `PaymentAttempt` payment reads.

The command reports mismatches without changing user-facing behavior. It does
not set `SNAILMAIL_PAYMENT_READ_MODEL=order_attempt`, create checkout links,
expire checkout links, run backfill `--apply`, alter `/pay`, or touch
fulfillment.

## Preconditions

- Platform has deployed current `main` to `snailmail-staging`.
- The release commit and Fly release ID are recorded.
- A staging database backup/snapshot ID is recorded.
- The order/attempt schema migrations are applied.
- The staging API process has the normal checkout-link secret env available.
- Keep staging runtime reads on legacy:

  ```text
  SNAILMAIL_PAYMENT_READ_MODEL unset or legacy
  ```

## Command Path

Run from the operator machine:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_PAYMENT_READ_MODEL=legacy SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Optional limited smoke first:

```text
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_PAYMENT_READ_MODEL=legacy SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity --limit 25"'
```

## Expected Clean Report

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: <expected count>
users_scanned: <expected count>
payment_views_compared: <expected count>
latest_open_compared: <expected count>
mismatches: 0
operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs
no payment read parity mismatches found
```

## Preserve Evidence

Create a redacted report file after the run:

```text
docs/payment-read-shadow-audit-staging-report-YYYY-MM-DD.md
```

Include:

- app: `snailmail-staging`;
- Fly org slug;
- release commit;
- Fly release ID;
- backup/snapshot source and ID;
- exact command path;
- report output;
- confirmation that `SNAILMAIL_PAYMENT_READ_MODEL` stayed `legacy` or unset;
- confirmation that no `--apply`, `/pay` behavior change, or fulfillment action
  ran.

Do not record secrets, database URLs, invite codes, checkout tokens, raw Stripe
URLs, addresses, or letter contents.

## Stop-The-Line Mismatches

Stop before any read flip if `mismatches` is nonzero or if the command exits
nonzero.

Mismatch rows identify:

- `SCOPE`: `payment_view`, `latest_open`, presentation, attempt, or attempt
  history location;
- `FIELD`: the mismatched read-model field;
- `PAYMENT_INTENT`, `ORDER`, and `ATTEMPT`: internal IDs for investigation;
- `LEGACY` and `ORDER_ATTEMPT`: redacted field values, using URL presence
  booleans rather than raw URLs.

Treat these as blocking:

- paid state mismatch;
- current/latest/paid/retryable attempt mismatch;
- checkout URL visibility mismatch;
- stale or superseded attempt mismatch;
- latest-open mismatch;
- order/attempt read error;
- missing order or attempt identity;
- historical attempt-count mismatch.

After a blocker, preserve the report, keep legacy reads, rerun
`snailmail-admin payments order-attempts backfill --dry-run`, and investigate
dual-write/backfill consistency before trying the audit again.
