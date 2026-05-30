# Staging Release Foundation

Date: 2026-05-30
Status: full Fly architecture accepted; real staging target not yet
provisioned.

This is the minimum staging and release lane needed to unblock Web Checkout's
real order/payment-attempt backfill dry-run while keeping live mail and other
irreversible behavior blocked.

This document does not approve a production-like apply, read-model flip, live
fulfillment worker, or live Lob send.

## Target Decision

Use Fly.io for the first real staging lane, matching the deployment direction in
`docs/project-context.md`. Architecture decision update: Option A, full Fly, is
accepted. Fly remains the compute platform, Fly Managed Postgres is accepted,
and staging stays the smaller instance of the intended production architecture.
Do not pivot this launch path to DigitalOcean, external Postgres, Railway,
Render, Supabase, a VPS, or unmanaged Fly Postgres.

The concrete Fly provisioning runbook lives in
`docs/fly-staging-provisioning.md`. It includes the accepted app names,
checked-in staging `fly.toml`, Docker build file, Postgres attachment steps,
secret names, backup commands, and no-op verification commands.
Review `docs/fly-staging-cost-note.md` before provisioning so the owner accepts
the expected monthly baseline.

Smallest reasonable staging target:

- One staging release image built from the reviewed commit.
- One Fly app or app group for the runnable processes:
  - API process: `cmd/snailmail-api`, public HTTPS for checkout bridge and
    webhooks.
  - SSH/TUI process: root app entrypoint, public SSH/TCP for operator/user
    staging sessions.
  - Worker/admin process: not always-on for the first Web Checkout dry-run;
    use one-shot operator commands from the staging environment.
- One durable Fly Managed Postgres staging database with backup or
  point-in-time restore support.
- Central logs with retention for API, SSH, and any one-shot worker/admin runs.

For the first Web Checkout dry-run, the absolute minimum real target is the
staging Postgres database plus an operator shell running the exact reviewed
commit against that database. Local Docker Postgres does not count as staging.

No external resources were created for this slice.

## Discovery On 2026-05-30

Initial discovery before the platform branch had:

- no `fly.toml`, Render, Railway, Supabase, Kubernetes, or deployment config;
- no committed `.env.staging` or staging secret template;
- only local Docker Postgres scaffolding in `docker-compose.yml` and
  `docs/postgres-smoke-test.md`;
- no shell-visible `SNAILMAIL_*`, `DATABASE_URL`, `POSTGRES*`, `PG*`,
  `STRIPE*`, or `LOB*` staging environment variables;
- authenticated `flyctl`, but `flyctl apps list` returned no apps;
- authenticated or installed Supabase CLI, but no linked/listed project.

Current `main` now has the accepted Fly staging proposal files under
`deploy/fly/staging/`, but no real Fly app, Managed Postgres cluster, secrets,
backup, or deploy has been created.

The real staging dry-run remains blocked on owner-side environment inputs, not
on the backfill command itself.

## Owner Inputs Required

Before Web Checkout can run the real staging dry-run, an owner must provide:

- the execution request to provision the accepted Fly staging target;
- The staging Postgres database target, exposed as one of:
  - `SNAILMAIL_DATABASE_URL` available only inside the staging environment, or
  - an in-environment command path that can run `snailmail-admin` without
    revealing the database URL to the local shell.
- A backup/snapshot source for the staging database and the exact
  backup/snapshot ID for the dry-run record.
- Staging secret-manager access for Stripe test-mode secrets, Lob test-mode
  secrets when needed, checkout-link secret, webhook secrets, and database URL.
- Central log access for the API/SSH/admin command output.
- A reviewed release commit to deploy or run.

Do not paste database URLs, provider ids, API keys, webhook secrets, full
addresses, or letter bodies into repo docs, screenshots, chat, or issue text.

## Environment Requirements

### Common

Set these for every staging process or command:

```text
SNAILMAIL_ENV=staging
SNAILMAIL_STORAGE=postgres
SNAILMAIL_DATABASE_URL=<secret-manager-value>
SNAILMAIL_MIGRATIONS_DIR=migrations
SNAILMAIL_PUBLIC_BASE_URL=https://<staging-host>
SNAILMAIL_CHECKOUT_LINK_SECRET=<unique-staging-secret>
```

`SNAILMAIL_CHECKOUT_LINK_SECRET` must be unique to staging. The local
development fallback is intentionally rejected outside local URLs and
production-like environments.

### API Process

Required for checkout bridge and webhook staging:

```text
SNAILMAIL_API_HOST=0.0.0.0
SNAILMAIL_API_PORT=23235
SNAILMAIL_PAYMENT_PROVIDER=stripe
STRIPE_SECRET_KEY=sk_test_...
STRIPE_WEBHOOK_SECRET=whsec_...
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
LOB_WEBHOOK_SECRET=<test-or-staging-webhook-secret-if-lob-webhooks-are-tested>
```

Stripe must stay in test mode. Do not configure `sk_live_...` in staging for
the Web Checkout dry-run.

### SSH/TUI Process

Required when staging exercises the terminal path:

```text
SNAILMAIL_HOST=0.0.0.0
SNAILMAIL_PORT=23234
SNAILMAIL_REQUIRE_INVITE=true
SNAILMAIL_INVITE_CODES=<secret-manager-values-if-operator-gating-is-used>
SNAILMAIL_PAYMENT_PROVIDER=stripe
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
```

Invite/access-code gating is an operator control only. It is not the product
launch model.

### Postgres

Staging Postgres must be a real durable database, not local Docker Postgres and
not the in-memory store.

Minimum requirements:

- dedicated staging database or restored staging snapshot;
- backup or point-in-time restore available before any apply decision;
- access restricted to staging app processes and operators;
- migrations applied through the current repo head, currently
  `0018_return_addresses.sql`;
- at minimum, Web Checkout backfill requires
  `0015_mail_orders_payment_attempts.sql`;
- no production database writes from a staging app or command.

Useful migration check from an operator shell with `psql` available:

```bash
set +x
psql "$SNAILMAIL_DATABASE_URL" -Atc \
  "select version from schema_migrations order by version"
```

Redact the database URL and do not copy full query output if it exposes
environment-specific details outside the operator record.

### Migration Process

The current runtime applies migrations during store open when
`SNAILMAIL_RUN_MIGRATIONS=true`.

Staging should have exactly one migration owner per deploy:

```text
SNAILMAIL_RUN_MIGRATIONS=true
```

Use that only for the controlled deploy/migration step. For steady-state API,
SSH, worker, and Web Checkout dry-run commands, use:

```text
SNAILMAIL_RUN_MIGRATIONS=false
```

That keeps the backfill dry-run report data-only after the schema is already at
the reviewed release commit.

### Stripe Test Mode

Staging Web Checkout requires:

```text
SNAILMAIL_PAYMENT_PROVIDER=stripe
STRIPE_SECRET_KEY=sk_test_...
STRIPE_WEBHOOK_SECRET=whsec_...
SNAILMAIL_PUBLIC_BASE_URL=https://<staging-host>
SNAILMAIL_CHECKOUT_LINK_SECRET=<unique-staging-secret>
```

Stripe webhook forwarding must target:

```text
https://<staging-host>/webhooks/stripe
```

The configured events should match the README Stripe local webhook list. Stripe
webhook logs and run notes must not include raw provider URLs or customer data.

### Lob Test Mode

For this Web Checkout dry-run, Lob submission should remain off:

```text
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
```

If an operator separately runs Lob test-mode verification, it must use a Lob
test key and the existing guarded command:

```bash
set +x
LOB_API_KEY=test_... \
SNAILMAIL_RETURN_NAME="Snail Mail" \
SNAILMAIL_RETURN_ADDRESS=$'1 Return Way\nNew York, NY 10001' \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
go run ./cmd/snailmail-admin fulfillment lob verify-test-submit \
  --confirm-lob-test-mode
```

That command rejects live Lob keys and does not touch queued fulfillment rows.

### Fulfillment Guard Defaults

These must stay false or fake for the Web Checkout staging dry-run:

```text
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
```

Do not configure live Lob sends in staging. Do not start an always-on
fulfillment worker as part of the Web Checkout backfill dry-run.

## Staging Database Path For Web Checkout

The preferred path is to run the command inside the staging environment so the
database URL never leaves the secret manager.

When a staging app exists, use the provider's one-shot shell equivalent. For
Fly, the shape is:

```bash
flyctl ssh console \
  -a <snailmail-staging-app> \
  --process-group <admin-or-api-process> \
  --command 'sh -lc '"'"'
set -euo pipefail
set +x
cd /app
export SNAILMAIL_STORAGE=postgres
export SNAILMAIL_RUN_MIGRATIONS=false
export SNAILMAIL_FULFILLMENT_ENABLED=false
export SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
./snailmail-admin payments order-attempts backfill --dry-run --limit 25
./snailmail-admin payments order-attempts backfill --dry-run
'"'"''
```

If the release image does not yet package `./snailmail-admin`, run the same
environment from a checked-out copy of the exact release commit and use:

```bash
go run ./cmd/snailmail-admin payments order-attempts backfill --dry-run --limit 25
go run ./cmd/snailmail-admin payments order-attempts backfill --dry-run
```

This fallback is only acceptable if `SNAILMAIL_DATABASE_URL` points at the real
staging database. It is not acceptable to substitute the local smoke-test
database and call it staging.

## Backup And Snapshot Record

Before any dry-run that may later inform an apply decision, capture a restorable
backup/snapshot of the staging database.

For accepted Fly Managed Postgres, capture the backup with:

```bash
flyctl mpg backup create "$FLY_MPG_CLUSTER_ID" --type full
flyctl mpg backup list "$FLY_MPG_CLUSTER_ID" --json
export FLY_MPG_BACKUP_ID="<backup-id-from-list-output>"
```

Record the resulting backup name/id or provider snapshot id in a private run
record created from:

```text
docs/staging-order-attempt-backfill-run-record-template.md
```

Exact fields:

```text
Backup/snapshot source:
Backup/snapshot ID:
```

If the run record is committed or shared outside the operator environment,
redact database URLs, provider ids, customer data, and any backup identifier
that the provider treats as sensitive.

## Web Checkout Dry-Run Procedure

1. Confirm the command is running from the reviewed release commit.
2. Confirm staging migrations are already applied through
   `0018_return_addresses.sql`.
3. Create or identify the restorable staging backup/snapshot.
4. Fill the run record template before running the full audit.
5. Run the limited dry-run:

   ```bash
   SNAILMAIL_STORAGE=postgres \
   SNAILMAIL_RUN_MIGRATIONS=false \
   SNAILMAIL_FULFILLMENT_ENABLED=false \
   SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
   go run ./cmd/snailmail-admin payments order-attempts backfill \
     --dry-run --limit 25
   ```

6. If the limited run has no stop-the-line issue, run the full dry-run:

   ```bash
   SNAILMAIL_STORAGE=postgres \
   SNAILMAIL_RUN_MIGRATIONS=false \
   SNAILMAIL_FULFILLMENT_ENABLED=false \
   SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
   go run ./cmd/snailmail-admin payments order-attempts backfill --dry-run
   ```

7. Preserve the full output in the run record or private operator log store.
8. Stop. Do not run apply from this staging-foundation slice.

## Explicitly Blocked

These actions remain blocked until separately approved:

- `snailmail-admin payments order-attempts backfill --apply`
- flipping TUI, API, checkout-link, payment-status, or fulfillment reads to the
  new order/payment-attempt tables
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`
- live Lob API keys for fulfillment submission
- always-on fulfillment worker loop for live sends
- committing secrets, database URLs, provider ids, full addresses, or letter
  bodies

## Current Blocker Summary

No real staging target exists yet from this branch's point of view.

Missing owner-side inputs:

- owner execution request for the accepted Fly staging target;
- staging Fly app;
- staging Postgres URL or in-environment admin command path;
- staging backup/snapshot source and id;
- staging Stripe test secrets and webhook secret;
- optional Lob test-mode secrets if address or fulfillment smoke checks are in
  scope;
- log retention destination and access.

Once those exist, Web Checkout can run the real dry-run using the procedure
above and the existing rollout checklist in
`docs/order-attempt-backfill-rollout.md`.
