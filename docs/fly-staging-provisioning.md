# Fly Staging Provisioning Runbook

Date: 2026-05-30
Status: full Fly architecture accepted; provisioning commands are prepared but
not executed.

This is the concrete provisioning slice for the minimum Fly staging lane
described in `docs/staging-release-foundation.md`.

Architecture decision: Option A, full Fly, is accepted. Fly remains the compute
platform, Fly Managed Postgres is the staging database, and staging stays the
smaller instance of the intended production architecture. Do not pivot this
launch path to DigitalOcean, external Postgres, Railway, Render, Supabase, a
VPS, or unmanaged Fly Postgres.

Review `docs/fly-staging-cost-note.md` before provisioning. It preserves the
cost estimate for transparency, but it is no longer an architecture selection
document.

The first target was Web Checkout's real staging dry-run. The current target is
the Stripe checkout/webhook proof through the staging SSH/TUI process. This
runbook intentionally does not enable fulfillment, does not start a worker
loop, does not run `--apply`, and does not flip payment read models.

## Stop Line

The architecture is approved, but execution is not automatic. Stop until the
owner explicitly asks you to run provisioning commands.

Do not run any of these without that explicit execution request:

- `flyctl apps create`
- `flyctl deploy`
- `flyctl mpg create`
- `flyctl mpg attach` or any command that sets a database URL secret
- `flyctl secrets set` with real secret values
- `flyctl scale count` when it starts paid Machines
- `flyctl scale vm` when it changes a running paid Machine

No provisioning, deploy, secret, backup, `--apply`, read-model flip,
fulfillment enablement, or worker-loop command was executed in this slice.

## Accepted Names

Use these exact values unless the owner reports a global name or org
collision:

- Fly org slug: `stamps.sh`
- Fly app: `snailmail-staging`
- Fly Managed Postgres cluster: `snailmail-staging-pg`
- Primary region: `iad`
- Public staging URL: `https://snailmail-staging.fly.dev`
- Database secret name attached to the app: `SNAILMAIL_DATABASE_URL`

The owner created the dedicated project org `stamps.sh` on 2026-05-30. Do not
create production-bound resources in a personal Fly org. If this org slug is
not available in the operator account, stop before provisioning and resolve Fly
access with the owner.

## Checked-In Staging Files

- `deploy/fly/staging/fly.toml`
- `deploy/fly/staging/Dockerfile`

The Docker image builds:

- `/app/snailmail-api`
- `/app/snailmail-admin`
- `/app/snailmail-sshd`
- `/app/snailmail-worker`
- `/app/migrations`

The active Fly config runs the `api` and `sshd` process groups. The API process
is the only migration owner. The SSH/TUI process uses the same staged Postgres
and Stripe test-mode configuration to exercise the terminal-to-web checkout
path without starting fulfillment.

## Process Groups

Active process group:

```text
api -> /app/snailmail-api
sshd -> /app/snailmail-sshd
```

The API process listens on `0.0.0.0:23235` and exposes `/healthz` through Fly's
HTTPS service. Its process command sets `SNAILMAIL_RUN_MIGRATIONS=true` so
exactly one active process owns startup migrations in this minimum staging
lane. The SSH/TUI process listens on `0.0.0.0:23234`, exposes a raw TCP service
on public port `23234`, and sets `SNAILMAIL_RUN_MIGRATIONS=false`.

Intentionally absent process groups:

- `worker`: defer until fulfillment preflight and alert routing are ready.
- `admin`: do not run as an always-on process. Use `flyctl ssh console` into
  the API Machine for one-shot operator commands.

SSH/TUI process-group config active in the checked-in `fly.toml`:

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

  [[services.tcp_checks]]
    grace_period = "10s"
    interval = "30s"
    timeout = "5s"
```

The `sshd` process group creates at least one paid SSH Machine for staging.

## Public SSH IPv4 Requirement

The staging SSH service is raw SSH/TCP on port `23234`. Fly's shared IPv4 can
serve non-80/443 TCP ports only when the Fly TLS handler is used, and SSH cannot
use that handler because OpenSSH clients expect the SSH server banner and key
exchange rather than a TLS handshake.

Current staging has satisfied this requirement:

```text
Dedicated IPv4: 137.66.13.150
Shared IPv4: released
Public SSH proof: snailmail-staging.fly.dev:23234 reaches Go/Wish auth path
```

For a fresh rebuild, before handing
`ssh -p 23234 invite-<redacted>@snailmail-staging.fly.dev` to Web Checkout from
an IPv4 operator network, allocate an owner-approved dedicated IPv4 for the
staging app:

```bash
flyctl ips list -a "$FLY_APP"
flyctl ips allocate-v4 -a "$FLY_APP"
flyctl ips list -a "$FLY_APP"
```

This is a paid Fly resource. Do not allocate it unless the owner approves that
specific public SSH fix. If the app still has a shared IPv4 after allocation,
release the shared IPv4 after confirming the dedicated address is attached so
the `.fly.dev` hostname resolves to the dedicated address:

```bash
flyctl ips release -a "$FLY_APP" "<old-shared-ipv4>"
```

After DNS converges, rerun the public SSH proof while tailing
`flyctl logs -a "$FLY_APP"` and confirm Wish records a redacted connect or
auth-rejection event for the public attempt.

See `docs/staging-ssh-public-path-investigation-2026-05-30.md` for the
redacted investigation and root-cause notes, and
`docs/staging-ssh-dedicated-ipv4-proof-2026-05-30.md` for the accepted
staging fix.

## SSH Host-Key Persistence

Staging uses a single always-on `sshd` Machine with Fly root filesystem
persistence enabled for that process group:

```toml
[[vm]]
  processes = ["sshd"]
  persist_rootfs = "always"
```

`snailmail-sshd` stores its Wish-generated host key at
`/app/.ssh/snailmail_ed25519`. Persisting the `sshd` Machine root filesystem
keeps that key stable across restarts and deploy updates for this Stripe proof
without adding another volume or secret. If staging later needs multiple SSH
Machines, blue/green replacement, or production-grade SSH host-key management,
move the host key into an explicit Fly Volume or owner-approved secret-managed
host-key workflow before scaling beyond one `sshd` Machine.

## Owner-Run Provisioning Commands

Set the accepted staging values:

```bash
export FLY_ORG="stamps.sh"
export FLY_REGION="iad"
export FLY_APP="snailmail-staging"
export FLY_MPG_NAME="snailmail-staging-pg"
```

Before provisioning, make sure `flyctl mpg create --help` lists
`--pg-major-version` and `flyctl mpg backup --help` lists backup commands. If
not, upgrade `flyctl` before continuing.

Create the app:

```bash
flyctl apps create "$FLY_APP" --org "$FLY_ORG"
```

Create the approved Fly Managed Postgres cluster:

```bash
flyctl mpg create \
  --name "$FLY_MPG_NAME" \
  --org "$FLY_ORG" \
  --region "$FLY_REGION" \
  --plan Basic \
  --pg-major-version 16 \
  --volume-size 10
```

Managed Postgres is paid infrastructure. If the CLI cannot create a Basic MPG
cluster, stop and resolve the CLI/account issue. Do not switch to unmanaged
Postgres or another provider.

Attach the cluster to the app using the app's expected database env var name:

```bash
flyctl mpg list --org "$FLY_ORG" --json
export FLY_MPG_CLUSTER_ID="<cluster-id-for-snailmail-staging-pg>"

flyctl mpg attach "$FLY_MPG_CLUSTER_ID" \
  -a "$FLY_APP" \
  --variable-name SNAILMAIL_DATABASE_URL
```

`flyctl mpg attach` sets the database connection string as an app secret. Do
not print or copy its value.

## Secrets To Set

Set names only in docs and chat. Put values only in Fly secrets or an
owner-approved secret manager.

Required for Web Checkout staging:

```text
SNAILMAIL_DATABASE_URL
SNAILMAIL_CHECKOUT_LINK_SECRET
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
```

Required for the staging fulfillment-alert webhook target:

```text
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN
```

`deploy/fly/staging/fly.toml` sets the non-secret alert sink shape:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=https://snailmail-staging.fly.dev/internal/fulfillment-alerts/staging-sink
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
```

Required for staging SSH/TUI operator access:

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
  STRIPE_WEBHOOK_SECRET="<whsec_secret>" \
  SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN="<secret>" \
  SNAILMAIL_INVITE_CODES="<owner-selected-invite-code>"

flyctl secrets deploy -a "$FLY_APP"
```

Do not invent an invite code that the operator cannot retrieve. If
`SNAILMAIL_INVITE_CODES` is missing, the SSH/TUI process can still run with
`SNAILMAIL_REQUIRE_INVITE=true`, but new operators cannot complete the proof
until the owner stores a known invite code as a Fly secret.

If `SNAILMAIL_DATABASE_URL` was not set by `flyctl mpg attach`, stop and fix the
database attachment. Do not paste the database URL into shell history.

## Deploy Commands

Deploy only after the owner explicitly asks to run provisioning and after
secrets are staged:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app "$FLY_APP" \
  --strategy rolling
```

Keep the API and SSH Machines at the priced staging size:

```bash
flyctl scale vm shared-cpu-1x \
  --vm-memory 256 \
  --process-group api \
  --app "$FLY_APP"

flyctl scale vm shared-cpu-1x \
  --vm-memory 256 \
  --process-group sshd \
  --app "$FLY_APP"
```

Confirm only the `api` and `sshd` process groups exist:

```bash
flyctl status -a "$FLY_APP"
flyctl machine list -a "$FLY_APP"
```

Do not scale or add `worker` in this slice.

## Staging Alert Target

Preferred staging target: the existing API process on the existing Fly app.

```text
Target URL: https://snailmail-staging.fly.dev/internal/fulfillment-alerts/staging-sink
Auth: Authorization: Bearer <SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN>
Cost: no added Fly app, Machine, database, or third-party account
Data posture: accepts redacted alert JSON and logs alert metadata only
```

The receiver is an HTTPS webhook target for staging alert delivery smoke checks.
It does not enable fulfillment, live Lob sends, or the worker loop.

After deploy, verify the route without starting the worker:

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment alerts webhook-smoke --confirm-alert-smoke"'
```

The expected output is:

```text
fulfillment_alert_webhook_smoke=true
sink: webhook
url_host: snailmail-staging.fly.dev
token_configured: true
timeout_seconds: 5
```

Acceptable fallback, only with principal/product approval: keep
`SNAILMAIL_FULFILLMENT_ALERT_SINK=log` and complete the log-only pilot exception
template in `docs/fulfillment-alert-routing-decision.md`. Do not treat that as
the default staging posture.

## Backup/Snapshot Capture

Backup source: Fly Managed Postgres backup for `snailmail-staging-pg`.

Capture a full backup before any Web Checkout dry-run that may later inform an
apply decision:

```bash
flyctl mpg backup create "$FLY_MPG_CLUSTER_ID" --type full
flyctl mpg backup list "$FLY_MPG_CLUSTER_ID" --json
export FLY_MPG_BACKUP_ID="<backup-id-from-list-output>"
```

Record the resulting backup ID in
`docs/staging-order-attempt-backfill-run-record-template.md`:

```text
Backup/snapshot source: Fly Managed Postgres cluster snailmail-staging-pg
Backup/snapshot ID: <redacted-or-private-backup-id>
```

If the installed `flyctl` does not have `flyctl mpg backup`, upgrade `flyctl`
or capture the backup from the Fly Managed Postgres dashboard. Do not switch to
unmanaged Fly Postgres.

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

After provisioning and deploy, these commands are read-only or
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

## Web Checkout Dry-Run Handoff Values

Use these values in the Web Checkout staging dry-run handoff:

```text
FLY_ORG=stamps.sh
FLY_REGION=iad
FLY_APP=snailmail-staging
FLY_MPG_NAME=snailmail-staging-pg
FLY_MPG_CLUSTER_ID=<cluster-id-from-fly-mpg-list>
FLY_MPG_BACKUP_ID=<backup-id-from-fly-mpg-backup-list>
SNAILMAIL_PUBLIC_BASE_URL=https://snailmail-staging.fly.dev
SNAILMAIL_DATABASE_URL source=Fly app secret set by flyctl mpg attach
Admin command path=flyctl ssh console -a snailmail-staging --process-group api
```

The dry-run record must also include the exact deployed git commit or image
release ID, the backup ID, and the redacted command output.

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
