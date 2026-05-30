# Staging SSH/TUI Entrypoint Run - 2026-05-30

Status: SSH/TUI entrypoint deployed; operator proof blocked on known invite code

This records the platform slice that exposed the staging SSH/TUI entrypoint for
the Stripe checkout/webhook proof. Do not add invite codes, provider keys,
database URLs, checkout tokens, addresses, or letter contents to this document.

## Target

```text
FLY_APP=snailmail-staging
FLY_ORG_SLUG_FOR_FLYCTL=stamps-sh
FLY_REGION=iad
SSH_HOST=snailmail-staging.fly.dev
SSH_PORT=23234
```

## Deploy

```text
Deployed commit=2616ecf
Fly release ID=RGb7R06QQkobJSLAZV1meKb1z
Fly release version=4
Image=registry.fly.io/snailmail-staging:deployment-01KSX9FXE86SSTS29QEV3ECNES
Deploy flag=--ha=false
```

`--ha=false` was used so Fly created one `sshd` Machine, matching the staging
host-key posture.

## Process Groups

```text
api  -> /app/snailmail-api   Machine 78416eef4d2078  started  1/1 checks passing
sshd -> /app/snailmail-sshd  Machine 287d9def5ed668  started  1/1 checks passing
```

Both Machines are `shared-cpu-1x:256MB` in `iad`.

## Host-Key Persistence

Staging uses one always-on `sshd` Machine with:

```text
persist_rootfs=always
host_key_path=/app/.ssh/snailmail_ed25519
host_key_file=present
```

This keeps the Wish-generated host key stable across restarts and deploy
updates for this proof. Do not scale SSH beyond one Machine without moving to
an explicit Fly Volume or owner-approved secret-managed host-key workflow.

## Verification

```text
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
git diff --check: passed
go test ./...: passed
go vet ./...: passed
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
invalid invite SSH attempt: connection closed, exit 255
```

Runtime/env checks from the `sshd` Machine:

```text
payment_provider=stripe
require_invite=true
fulfillment_enabled=false
live_sends=false
worker_loop=false
invite_codes=missing
```

Startup logs confirm:

```text
snail-mail storage: postgres
snail-mail payments: stripe
snail-mail address validation: fake
snail-mail listening on ssh 0.0.0.0:23234
```

## Backup

Fresh pre-proof backup:

```text
Managed Postgres cluster ID=dzx6qo6mj6krjpv5
Backup ID=backup_1780173421_b0b7edea69682a3e
Backup type=full
Backup status=completed
Started=2026-05-30T20:37:02Z
Stopped=2026-05-30T20:37:05Z
```

## Remaining Owner Input

`SNAILMAIL_INVITE_CODES` is not currently set on `snailmail-staging`. A new
operator cannot connect until the owner sets an owner-known invite code as a
Fly secret and deploys/syncs that secret.

Set by name only:

```bash
flyctl secrets set -a snailmail-staging SNAILMAIL_INVITE_CODES="<owner-known-code>"
```

Do not print the invite code in docs, logs, or chat.

## Guardrails

```text
Worker loop enabled: no
Fulfillment enabled: no
Live Lob sends enabled: no
Payment read-model flip: no
Backfill --apply: no
Secrets exposed: no
```
