# Production Pre-Cutover Readiness Runbook - 2026-06-01

Status: planning/runbook only; no production resources created.

This runbook prepares the next production-readiness slice from the accepted
Fly production plan without performing public cutover. It is deliberately
operator-facing: record exact IDs here when the owner approves provisioning,
but do not add database URLs, API keys, webhook signing secrets, invite codes,
checkout URLs, postal addresses, provider object IDs, or letter content.

## Stop Line

This slice does not approve or execute:

```text
flyctl apps create
flyctl mpg create
flyctl mpg attach
flyctl deploy
flyctl ips allocate-v4
flyctl certs add
flyctl secrets set/import
DNS record changes for stamps.sh
Stripe production webhook endpoint creation
production provider secret changes
fulfillment worker loop enablement
fulfillment live sends
payment read-model production flips
```

All commands below are prepared command shapes for the owner-approved run.

## Accepted Production Values

```text
Fly org display name: stamps.sh
Fly org slug for flyctl, if required by CLI: stamps-sh
Primary region: iad
Production app: snailmail-production
Production MPG cluster: snailmail-production-pg
Public base URL: https://stamps.sh
Database secret name: SNAILMAIL_DATABASE_URL
```

Use the CLI value that `flyctl orgs list` shows for the `stamps.sh` org before
creating resources. Staging run records used the slug `stamps-sh` for `flyctl`.

Recommended operator shell setup after approval:

```bash
export FLY_ORG_DISPLAY="stamps.sh"
export FLY_ORG_CLI="stamps-sh"
export FLY_REGION="iad"
export FLY_APP="snailmail-production"
export FLY_MPG_NAME="snailmail-production-pg"
export SNAILMAIL_PUBLIC_BASE_URL="https://stamps.sh"
```

## Production Provisioning Run Record

Fill this table during the approved production provisioning run. Leave unknown
values blank until real Fly/Stripe/DNS output exists.

```text
Owner approval:
Operator:
Run date:
Source git commit:
Build image:
Fly app:
Fly app hostname:
Fly org:
Primary region:
API Machine ID:
SSHD Machine ID:
Worker Machine count:
MPG cluster name:
MPG cluster ID:
MPG plan:
MPG storage:
Database app secret name:
Pre-deploy backup ID:
Post-deploy backup ID:
Dedicated IPv4:
Anycast IPv6:
stamps.sh cert status:
www.stamps.sh cert status:
ssh.stamps.sh cert status:
DNS records changed:
Stripe mode:
Stripe webhook endpoint ID:
Stripe webhook secret source:
SSH host-key fingerprint:
Log export app:
Log export sink:
Restore drill target:
Restore drill backup ID:
Rollback notes:
```

Prepared app and database commands, not to run until approved:

```bash
flyctl apps create "$FLY_APP" --org "$FLY_ORG_CLI"

flyctl mpg create \
  --name "$FLY_MPG_NAME" \
  --org "$FLY_ORG_CLI" \
  --region "$FLY_REGION" \
  --plan Basic \
  --pg-major-version 16 \
  --volume-size 10

flyctl mpg list --org "$FLY_ORG_CLI" --json
export FLY_MPG_CLUSTER_ID="<cluster-id-for-snailmail-production-pg>"

flyctl mpg attach "$FLY_MPG_CLUSTER_ID" \
  -a "$FLY_APP" \
  --variable-name SNAILMAIL_DATABASE_URL
```

`flyctl mpg attach` sets `SNAILMAIL_DATABASE_URL` as a Fly app secret. Do not
print, copy, screenshot, or commit the value.

Set production secrets only by name after owner approval:

```text
SNAILMAIL_DATABASE_URL
SNAILMAIL_CHECKOUT_LINK_SECRET
SNAILMAIL_INVITE_CODES
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
```

Deferred until separate fulfillment approval:

```text
LOB_API_KEY
LOB_WEBHOOK_SECRET
SNAILMAIL_RETURN_NAME
SNAILMAIL_RETURN_ADDRESS
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN
```

Expected initial runtime guardrails:

```text
SNAILMAIL_ENV=production
SNAILMAIL_STORAGE=postgres
SNAILMAIL_PUBLIC_BASE_URL=https://stamps.sh
SNAILMAIL_REQUIRE_INVITE=true
SNAILMAIL_PAYMENT_PROVIDER=stripe
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_ALERT_SINK=log
```

`deploy/fly/production/fly.toml` is prepared for this posture. It mirrors the
staging API/SSHD process shape, keeps `api` as the only migration owner, leaves
the worker process absent, and keeps fulfillment/live sends disabled. It
intentionally uses the fake address provider until the owner approves a
production Lob address-validation mode and secret posture.

Prepared no-op config validation:

```bash
flyctl config validate --strict --config deploy/fly/production/fly.toml
```

Deploy command shape after app, database, and secrets exist:

```bash
flyctl deploy \
  --config deploy/fly/production/fly.toml \
  --app "$FLY_APP" \
  --strategy rolling
```

Prepared IP and certificate commands, not to run until the app is healthy on
its Fly hostname:

```bash
flyctl ips allocate-v4 -a "$FLY_APP"
flyctl ips list -a "$FLY_APP"

flyctl certs add stamps.sh -a "$FLY_APP"
flyctl certs add www.stamps.sh -a "$FLY_APP"
flyctl certs add ssh.stamps.sh -a "$FLY_APP"

flyctl certs check stamps.sh -a "$FLY_APP"
flyctl certs check www.stamps.sh -a "$FLY_APP"
flyctl certs check ssh.stamps.sh -a "$FLY_APP"
```

Do not change DNS until app health, raw SSH, certificates, Stripe endpoint
posture, and rollback levers are ready.

## Central Log Export

Recommendation: use a dedicated Fly Log Shipper app scoped to
`snailmail-production`, with Better Stack/Logtail as the first suggested sink
unless the owner already has an approved Datadog, S3, or other Vector-supported
destination. This keeps application code unchanged, uses Fly's documented log
stream, and avoids making Fly live-tail the long-term retention plan.

Proposed log export footprint:

```text
Fly app: snailmail-production-log-shipper
Fly org: stamps.sh
Subject filter: logs.snailmail-production.>
Initial retention target: 30 days
Initial scope: api and sshd logs for snailmail-production
Future scope: add worker logs only when worker loop is approved
Public service exposure: none required
```

Owner input needed before implementation:

```text
Selected log sink provider
Log sink ingest token or credentials
Retention period approval
Confirmation that provider terms are acceptable for operational logs
```

Required secret names depend on the selected sink. For the Fly-documented
Better Stack/Logtail path, use names only:

```text
ORG
ACCESS_TOKEN
SUBJECT
LOGTAIL_TOKEN
```

Prepared implementation path, not to run until approved:

```bash
mkdir snailmail-production-log-shipper
cd snailmail-production-log-shipper

fly launch \
  --no-deploy \
  --image ghcr.io/superfly/fly-log-shipper:latest \
  --name snailmail-production-log-shipper \
  --org "$FLY_ORG_CLI"

fly tokens create readonly "$FLY_ORG_CLI"

fly secrets set -a snailmail-production-log-shipper \
  ORG="$FLY_ORG_CLI" \
  ACCESS_TOKEN="<readonly-fly-token>" \
  SUBJECT="logs.snailmail-production.>" \
  LOGTAIL_TOKEN="<log-sink-token>"
```

Edit the generated log shipper `fly.toml` before deploy so it has no public
HTTP exposure. Fly's Log Shipper docs use an internal Vector port:

```toml
[[services]]
  http_checks = []
  internal_port = 8686
```

Deploy and verify after approval:

```bash
fly deploy -a snailmail-production-log-shipper
fly logs -a snailmail-production-log-shipper
```

Verification evidence to record:

```text
Log shipper Fly app:
Log shipper release:
Subject filter:
Sink provider:
Retention:
Sink health:
Production app log sample found by app name:
Secret values printed: no
```

Before enabling export, confirm application logs do not contain secrets,
database URLs, raw Stripe Checkout URLs, full invite codes, full addresses, or
letter bodies.

## Backup And Restore Drill

Goal: prove a production Fly Managed Postgres backup can be restored and
inspected without touching staging, production, customers, providers, live
mail, or secrets in docs.

The restore target must be temporary and non-production. Do not restore into
`snailmail-production-pg` or `snailmail-staging-pg`.

Prepared backup commands, not to run until production MPG exists:

```bash
flyctl mpg backup create "$FLY_MPG_CLUSTER_ID" --type full
flyctl mpg backup list "$FLY_MPG_CLUSTER_ID" --json
export FLY_MPG_BACKUP_ID="<backup-id-from-list-output>"
```

Prepared restore drill commands, not to run until owner approves the temporary
cluster cost:

```bash
export FLY_RESTORE_MPG_NAME="snailmail-production-restore-drill-$(date -u +%Y%m%d)"

flyctl mpg create \
  --name "$FLY_RESTORE_MPG_NAME" \
  --org "$FLY_ORG_CLI" \
  --region "$FLY_REGION" \
  --plan Basic \
  --pg-major-version 16 \
  --volume-size 10

flyctl mpg list --org "$FLY_ORG_CLI" --json
export FLY_RESTORE_MPG_CLUSTER_ID="<temporary-restore-cluster-id>"

flyctl mpg restore "$FLY_RESTORE_MPG_CLUSTER_ID" \
  --backup-id "$FLY_MPG_BACKUP_ID"

flyctl mpg status "$FLY_RESTORE_MPG_CLUSTER_ID"
```

Read-only validation path:

```bash
flyctl mpg connect "$FLY_RESTORE_MPG_CLUSTER_ID"
```

Run redacted count-only SQL. Do not select names, addresses, letter text,
checkout tokens, provider IDs, emails, or raw JSON payloads:

```sql
SELECT COUNT(*) AS schema_migrations_count FROM schema_migrations;
SELECT COUNT(*) AS users_count FROM users;
SELECT COUNT(*) AS letters_count FROM letters;
SELECT COUNT(*) AS mail_orders_count FROM mail_orders;
SELECT COUNT(*) AS payment_attempts_count FROM payment_attempts;
SELECT COUNT(*) AS fulfillment_submissions_count FROM fulfillment_submissions;
SELECT COUNT(*) AS address_validations_count FROM address_validations;
```

Optional app-level read-only checks can run only against the restored database
URL and only if the operator can provide that URL without printing it:

```bash
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
SNAILMAIL_DATABASE_URL="<restored-db-url-from-secret-manager>" \
./snailmail-admin payments order-attempts backfill --dry-run --limit 25
```

Restore drill evidence to record:

```text
Source production MPG cluster:
Source backup ID:
Restore target cluster:
Restore started:
Restore completed:
Count-only validation passed:
Admin dry-run against restore passed:
Provider writes performed: no
Mail sends performed: no
Secrets printed: no
Cleanup approved:
Cleanup completed:
```

Destroying the temporary cluster is itself a paid-resource mutation and should
be recorded:

```bash
flyctl mpg destroy "$FLY_RESTORE_MPG_CLUSTER_ID"
```

## SSH Host-Key Persistence And Recording

Production should start with the staging-proven posture only for a private,
invite-gated pilot:

```text
sshd Machines: 1
persist_rootfs: always
host key path: /app/.ssh/snailmail_ed25519
public port: 23234
invite gate: required
```

This is acceptable for the first production proof because there is only one
`sshd` Machine and no public cutover. It is not the broader launch posture.

Before opening beyond the private pilot, choose one stronger host-key path:

```text
Option A, preferred: Fly Volume mounted at /app/.ssh for the sshd process.
Option B: code-supported secret-managed host key loaded at sshd startup.
```

Do not scale `sshd` above one Machine or replace the Machine without recording
and intentionally communicating a host-key fingerprint change.

Host-key recording commands after the production SSH service exists:

```bash
ssh-keyscan -p 23234 "$FLY_APP.fly.dev" 2>/dev/null \
  | ssh-keygen -lf -

ssh-keyscan -p 23234 stamps.sh 2>/dev/null \
  | ssh-keygen -lf -

ssh-keyscan -p 23234 ssh.stamps.sh 2>/dev/null \
  | ssh-keygen -lf -
```

Record only the fingerprint and hostname, not invite codes:

```text
Host:
Port:
Fingerprint algorithm:
Fingerprint:
Captured at:
Captured by:
Machine ID:
Machine image:
Host-key persistence mode:
```

If the fingerprint changes unexpectedly, stop the production proof, rotate
known_hosts guidance, and preserve a blocker report before asking users to
connect.

## Production Stripe Webhook Setup

Selected mode for this pre-cutover runbook: Stripe test-mode private production
smoke. Do not create a live-mode Stripe endpoint or set live Stripe secrets
without separate owner approval.

Target endpoint after production app, HTTPS, and DNS are ready:

```text
URL: https://stamps.sh/webhooks/stripe
Mode: Stripe test mode
Fly app secret updated by name: STRIPE_WEBHOOK_SECRET
```

Events to enable:

```text
checkout.session.completed
checkout.session.async_payment_succeeded
checkout.session.async_payment_failed
checkout.session.expired
payment_intent.succeeded
payment_intent.payment_failed
payment_intent.canceled
payment_intent.processing
```

Pre-create safety scan:

```bash
stripe webhook_endpoints list \
  --limit 100 \
  --api-key "$STRIPE_SECRET_KEY"
```

Confirm there is exactly one intended endpoint for
`https://stamps.sh/webhooks/stripe` in the selected Stripe mode. If an endpoint
already exists but its signing secret is unavailable, stop and decide whether
to rotate by creating a replacement endpoint and updating Fly
`STRIPE_WEBHOOK_SECRET`.

Create or update path after approval:

```bash
stripe webhook_endpoints create \
  --url "https://stamps.sh/webhooks/stripe" \
  --enabled-events checkout.session.completed,checkout.session.async_payment_succeeded,checkout.session.async_payment_failed,checkout.session.expired,payment_intent.succeeded,payment_intent.payment_failed,payment_intent.canceled,payment_intent.processing \
  --api-key "$STRIPE_SECRET_KEY"

printf 'STRIPE_WEBHOOK_SECRET=<endpoint-signing-secret>\n' \
  | flyctl secrets import -a "$FLY_APP"
```

The endpoint signing secret is returned only at creation time. Pipe it directly
to Fly or an owner-approved secret manager. Do not paste it into docs, chat, or
logs.

Post-config verification:

```text
matching_endpoints=1
livemode=false
status=enabled
events match list above
Fly STRIPE_WEBHOOK_SECRET deployed
curl -fsS https://stamps.sh/healthz returns ok
unsigned POST /webhooks/stripe rejects
signed Stripe test checkout event is accepted during private proof
```

Unsigned webhook rejection command shape:

```bash
curl -sS -o /tmp/stripe-webhook-status.txt -w "%{http_code}\n" \
  -X POST "https://stamps.sh/webhooks/stripe" \
  -H "Content-Type: application/json" \
  --data '{}'
```

Expected result is a non-2xx rejection because the request has no valid Stripe
signature. Record the HTTP status only.

## Owner Inputs Still Required

```text
Explicit approval to provision production Fly resources
Owner review/approval of deploy/fly/production/fly.toml
Production secret values from owner vault
Selected Stripe mode confirmation beyond this test-mode private smoke
Production Lob address-validation mode approval, if moving beyond fake
Selected central log sink and token
Approval for temporary MPG restore drill cost
Host-key persistence choice before broad launch
DNS provider access and approval for stamps.sh records
```

## Sources

- Accepted production topology: `docs/production-environment-plan.md`
- Fly Managed Postgres local CLI help: `flyctl mpg --help`,
  `flyctl mpg restore --help`
- Fly Log Export: https://fly.io/docs/monitoring/exporting-logs/
- Fly Production Checklist: https://fly.io/docs/apps/going-to-production/
