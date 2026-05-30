# Fly Staging Provisioning Run - 2026-05-30

Status: completed

This records the first real Fly staging environment for `stamps.sh`. Do not add
secret values to this document. Keep provider keys, webhook secrets, database
URLs, full addresses, and letter content in Fly secrets or the operator vault.

## Target

- Fly org: `stamps.sh`
- Fly org slug for `flyctl`: `stamps-sh`
- App: `snailmail-staging`
- Region: `iad`
- Public base URL: `https://snailmail-staging.fly.dev`
- Managed Postgres cluster: `snailmail-staging-pg`
- Managed Postgres cluster ID: `dzx6qo6mj6krjpv5`
- Managed Postgres plan: `basic`
- Managed Postgres storage: `10GB`
- App Machine: one `api` Machine, `shared-cpu-1x:256MB`

The staging deployment intentionally has no SSH/TUI process group and no worker
loop.

## Secrets

Secrets were set by name only:

```text
SNAILMAIL_DATABASE_URL
SNAILMAIL_CHECKOUT_LINK_SECRET
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
```

`SNAILMAIL_DATABASE_URL` is the Fly app secret produced by attaching the MPG
cluster. The DB attachment was rotated to a new app-specific MPG user after
operator verification found that some `flyctl mpg status --json` output includes
credentials.

## Deploy

- Deployed git commit: `9c21f4b`
- Image: `registry.fly.io/snailmail-staging:deployment-01KSX54ATS86ZAFQAXZSGEF2DV`
- Fly release version: `2`
- Fly release ID: `L4gbaJ933MmgDHgQjjLNJMv8l`

## Verification

- `git diff --check`: passed
- `go test ./...`: passed
- `go vet ./...`: passed
- `curl -fsS https://snailmail-staging.fly.dev/healthz`: `ok`
- Fly app status: one `api` Machine started in `iad`, `1/1` checks passing
- Admin help no-op: printed backfill usage; exited `1` because Go flag help was
  requested
- Fulfillment read-only no-op: `no fulfillment submissions matched`

## Backup

- Source: Fly Managed Postgres backup for `snailmail-staging-pg`
- Backup ID: `backup_1780169032_0613dc5345dbf5d0`
- Status: `completed`
- Type: `full`
- Completed window: `2026-05-30T19:23:54Z` to `2026-05-30T19:23:56Z`

## Web Checkout Handoff

Use these values for the real staging order-attempt backfill dry-run:

```text
FLY_ORG=stamps.sh
FLY_ORG_SLUG_FOR_FLYCTL=stamps-sh
FLY_REGION=iad
FLY_APP=snailmail-staging
FLY_MPG_NAME=snailmail-staging-pg
FLY_MPG_CLUSTER_ID=dzx6qo6mj6krjpv5
FLY_MPG_BACKUP_ID=backup_1780169032_0613dc5345dbf5d0
SNAILMAIL_PUBLIC_BASE_URL=https://snailmail-staging.fly.dev
SNAILMAIL_DATABASE_URL source=Fly app secret SNAILMAIL_DATABASE_URL
Admin command path=flyctl ssh console -a snailmail-staging --process-group api
```

Limited dry-run command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run --limit 25"'
```

Full dry-run command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run"'
```

No `--apply`, read-model flip, worker loop, live Lob send, or fulfillment
enablement is approved by this provisioning run.
