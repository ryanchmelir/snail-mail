# Staging Order Attempt Backfill Run Record

Status: pending
Date:
Operator:
Branch:
Commit:
Environment:

Use this template for the real staging dry-run of:

```text
snailmail-admin payments order-attempts backfill --dry-run
```

Do not commit or share an unredacted run record. Redact database URLs, provider
ids, API keys, webhook secrets, full addresses, letter bodies, and customer
data.

## Target

Staging app or command path:
Staging database source: secret manager / in-environment only
Database URL redacted: yes/no
Release image or checkout commit:
Migrations verified through:

## Backup/Snapshot

Backup/snapshot source:
Backup/snapshot ID:
Backup/snapshot captured before dry-run: yes/no
Restore owner:

## Safety Flags

`--apply` run: no
Read-model flip deployed: no
`SNAILMAIL_FULFILLMENT_ENABLED`: false
`SNAILMAIL_FULFILLMENT_LIVE_SENDS`: false
Lob key mode: test / not configured
Stripe key mode: test

## Commands

Limited dry-run command:

```bash
SNAILMAIL_STORAGE=postgres \
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
go run ./cmd/snailmail-admin payments order-attempts backfill \
  --dry-run --limit 25
```

Full dry-run command:

```bash
SNAILMAIL_STORAGE=postgres \
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
go run ./cmd/snailmail-admin payments order-attempts backfill --dry-run
```

## Limited Dry-Run Output

Paste or link redacted output here.

## Full Dry-Run Output

Paste or link redacted output here.

## Review

Dry-run command exited zero: yes/no
`mode: dry-run` present: yes/no
Dry-run created/updated counters are zero: yes/no
Error issues present: yes/no
Warnings reviewed by checkout owner: yes/no/not applicable
Counts plausible for staging data shape: yes/no

Decision:

```text
No apply is approved by this run record.
```

Reviewer notes:
