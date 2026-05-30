# Fly Staging Provisioning Proposal

Date: 2026-05-30
Status: proposal only; no Fly apps, databases, deploys, or secrets were
created.

This is the concrete provisioning slice for the minimum Fly staging lane
described in `docs/staging-release-foundation.md`.

Review `docs/fly-staging-cost-note.md` before provisioning. It estimates the
current proposed baseline at roughly `$43/month`, mostly from Managed Postgres,
and names the cheaper unmanaged Postgres fallback if that is too high for this
stage.

The first target is Web Checkout's real staging dry-run. It intentionally does
not enable fulfillment, does not start a worker loop, does not run
`--apply`, and does not flip payment read models.

## Stop Line

Stop and get owner approval before running any command that creates or pays for
infrastructure:

- `flyctl apps create`
- `flyctl launch` without `--no-create`
- `flyctl deploy`
- `flyctl mpg create`
- `flyctl postgres create`
- `flyctl mpg attach` or any command that sets a database URL secret
- `flyctl secrets set` with real secret values
- `flyctl scale count` when it starts paid Machines

The commands below are the proposed runbook. They were not executed in this
slice.

## Proposed Names

Use these exact names unless the Fly organization reports a global name
collision:

- Fly app: `snailmail-staging`
- Fly Managed Postgres cluster: `snailmail-staging-pg`
- Primary region: `iad`
- Public staging URL: `https://snailmail-staging.fly.dev`
- Database secret name attached to the app: `SNAILMAIL_DATABASE_URL`

If any name is unavailable, stop and ask the owner to approve the replacement
name, then update `deploy/fly/staging/fly.toml` and this document in the same
change.

## Checked-In Proposal Files

- `deploy/fly/staging/fly.toml`
- `deploy/fly/staging/Dockerfile`

The Docker image builds:

- `/app/snailmail-api`
- `/app/snailmail-admin`
- `/app/snailmail-sshd`
- `/app/snailmail-worker`
- `/app/migrations`

The active Fly config runs only the `api` process group. That gives operators a
real app environment and a packaged `snailmail-admin` binary without starting
SSH/TUI or fulfillment. The API process is the staging migration owner for this
minimum slice.

## Process Groups

Active process group:

```text
api -> /app/snailmail-api
```

The API process listens on `0.0.0.0:23235` and exposes `/healthz` through Fly's
HTTPS service. Its process command sets `SNAILMAIL_RUN_MIGRATIONS=true` so
exactly one active process owns startup migrations in this minimum staging
lane.

Intentionally absent process groups:

- `sshd`: defer until the owner approves a public SSH/TUI staging endpoint and
  the host-key persistence posture.
- `worker`: defer until fulfillment preflight and alert routing are ready.
- `admin`: do not run as an always-on process. Use `flyctl ssh console` into
  the API Machine for one-shot operator commands.

Future SSH/TUI process-group proposal, not active in the checked-in
`fly.toml`:

```toml
[env]
  SNAILMAIL_HOST = "0.0.0.0"
  SNAILMAIL_PORT = "23234"
  SNAILMAIL_REQUIRE_INVITE = "true"

[processes]
  sshd = "sh -lc 'SNAILMAIL_RUN_MIGRATIONS=false exec /app/snailmail-sshd'"

[[services]]
  processes = ["sshd"]
  internal_port = 23234
  protocol = "tcp"
  auto_stop_machines = "off"
  auto_start_machines = true
  min_machines_running = 1

  [[services.ports]]
    port = 23234
```

Do not add the `sshd` process group before accepting that a deploy will create
at least one SSH Machine for that process group.

## Owner-Approved Provisioning Commands

Set the owner-approved organization first:

```bash
export FLY_ORG="<owner-approved-org>"
export FLY_REGION="iad"
export FLY_APP="snailmail-staging"
export FLY_MPG_NAME="snailmail-staging-pg"
```

Create the app:

```bash
flyctl apps create "$FLY_APP" --org "$FLY_ORG"
```

Create the smallest owner-approved Managed Postgres cluster:

```bash
flyctl mpg create \
  --name "$FLY_MPG_NAME" \
  --org "$FLY_ORG" \
  --region "$FLY_REGION" \
  --plan Basic \
  --pg-major-version 16 \
  --volume-size 10
```

Managed Postgres is paid infrastructure. If the installed `flyctl` does not
support these flags, stop, upgrade `flyctl`, or have the owner create the
cluster in the Fly dashboard. Do not silently switch to unmanaged Postgres.

Attach the cluster to the app using the app's expected database env var name:

```bash
flyctl mpg list --org "$FLY_ORG"
flyctl mpg attach "<cluster-id-for-snailmail-staging-pg>" \
  -a "$FLY_APP" \
  --variable-name SNAILMAIL_DATABASE_URL
```

`flyctl mpg attach` sets the database connection string as an app secret. Do
not print or copy its value.

## Secrets To Set

Set names only in docs. Use Fly secrets or an owner-approved secret manager for
values.

Required for Web Checkout staging:

```text
SNAILMAIL_DATABASE_URL
SNAILMAIL_CHECKOUT_LINK_SECRET
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
```

Required if operator access-code gating is used:

```text
SNAILMAIL_INVITE_CODES
```

Optional only for separate Lob test-mode smoke checks:

```text
LOB_API_KEY
LOB_WEBHOOK_SECRET
SNAILMAIL_RETURN_NAME
SNAILMAIL_RETURN_ADDRESS
```

Required values by mode:

- `STRIPE_SECRET_KEY` must be Stripe test mode.
- `LOB_API_KEY`, if set, must be Lob test mode for this staging slice.
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS` stays `false` in `fly.toml`; do not set a
  secret or env override that changes it.

Shape of the owner-run command:

```bash
flyctl secrets set -a "$FLY_APP" --stage \
  SNAILMAIL_CHECKOUT_LINK_SECRET="<secret>" \
  STRIPE_SECRET_KEY="<sk_test_secret>" \
  STRIPE_WEBHOOK_SECRET="<whsec_secret>"

flyctl secrets deploy -a "$FLY_APP"
```

If `SNAILMAIL_DATABASE_URL` was not set by `flyctl mpg attach`, stop and fix the
database attachment. Do not paste the database URL into shell history.

## Deploy Commands

Deploy only after owner approval and after secrets are staged:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app "$FLY_APP" \
  --strategy rolling
```

Keep the API Machine at the priced staging size:

```bash
flyctl scale vm shared-cpu-1x \
  --vm-memory 256 \
  --process-group api \
  --app "$FLY_APP"
```

Confirm only the `api` process group exists:

```bash
flyctl status -a "$FLY_APP"
flyctl machine list -a "$FLY_APP"
```

Do not scale or add `sshd` or `worker` in this slice.

## Backup/Snapshot Capture

Preferred source: Fly Managed Postgres backup for
`snailmail-staging-pg`.

Capture a full backup before any Web Checkout dry-run that may later inform an
apply decision:

```bash
flyctl mpg backup create "<cluster-id-for-snailmail-staging-pg>" --type full
flyctl mpg backup list "<cluster-id-for-snailmail-staging-pg>" --json
```

Record the resulting backup ID in
`docs/staging-order-attempt-backfill-run-record-template.md`:

```text
Backup/snapshot source: Fly Managed Postgres cluster snailmail-staging-pg
Backup/snapshot ID: <redacted-or-private-backup-id>
```

If the installed `flyctl` does not have `flyctl mpg backup`, use the Fly
dashboard or upgrade `flyctl`. For an owner-approved unmanaged Fly Postgres
fallback only, use:

```bash
flyctl postgres backup create -a <staging-postgres-app> \
  --name order-attempt-backfill-$(date -u +%Y%m%dT%H%M%SZ)
flyctl postgres backup list -a <staging-postgres-app>
```

Do not proceed to the dry-run without a restorable backup/snapshot source and a
recorded ID.

## First No-Op Verification

These checks do not create Fly resources:

```bash
flyctl auth whoami
flyctl config validate --strict --config deploy/fly/staging/fly.toml
go build ./...
go test ./...
go vet ./...
```

If Docker is available locally, verify the image build without pushing or
deploying:

```bash
docker build -f deploy/fly/staging/Dockerfile .
```

After owner-approved provisioning and deploy, these commands are read-only or
no-op with respect to app data and mail:

```bash
curl -fsS https://snailmail-staging.fly.dev/healthz

flyctl ssh console -a "$FLY_APP" --process-group api \
  --command 'sh -lc "cd /app && ./snailmail-admin payments order-attempts backfill --help"'

flyctl ssh console -a "$FLY_APP" --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions list --limit 1"'
```

The first command verifies the deployed API. The second verifies the admin
binary without opening storage. The third verifies Postgres connectivity through
a read-only admin list command while keeping fulfillment disabled.

## Web Checkout Dry-Run Command Path

Only after the no-op checks pass and the backup/snapshot ID is recorded:

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run --limit 25"'

flyctl ssh console -a "$FLY_APP" --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run"'
```

Stop after the full dry-run report. Do not run `--apply` from this slice.

## References

- Fly process groups:
  https://fly.io/docs/launch/processes/
- Fly app configuration:
  https://fly.io/docs/reference/configuration/
- Fly Managed Postgres:
  https://fly.io/docs/mpg/
- Fly Managed Postgres attach:
  https://fly.io/docs/flyctl/mpg-attach/
- Fly Managed Postgres backups:
  https://fly.io/docs/flyctl/mpg-backup/
