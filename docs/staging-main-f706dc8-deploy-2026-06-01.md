# Staging Main f706dc8 Deploy - 2026-06-01

Status: current integrated `main` commit `f706dc8` deployed to
`snailmail-staging`; staging checks passed.

This report records the release-candidate staging deploy that makes the
`structured-lob-proof` admin command available for Address, the card-only
`stamps.sh letter` Stripe Checkout params available to SSHD/API, the latest TUI
launch-path structured address QA fixes available for live SSH testing, and an
exact integrated release available for Fulfillment preflight evidence. Do not
add secrets, invite codes, database URLs, raw Stripe Checkout URLs, provider
object IDs, checkout tokens, full addresses, or letter contents to this
document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: f706dc8bede7b75ff65fd404f038326411133e6d
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

## Pre-Deploy Checks

```text
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
local admin command discovery: structured-lob-proof present
```

The checked-in staging config still runs only the `api` and `sshd` process
groups. API remains the migration owner; `sshd` runs with
`SNAILMAIL_RUN_MIGRATIONS=false`.

No secret values were printed, recorded, changed, or committed.

Local quality checks after recording the deploy report:

```text
git diff --check: passed
go test ./...: passed
go vet ./...: passed
```

## Deploy

Successful command:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling \
  --remote-only \
  --depot=false
```

The first deploy attempt waited on the Depot builder and was cancelled before
an image was built or a release was created. A local-only retry did not build
because `flyctl` could not use the local Docker daemon for the deployment
image. The successful deploy used the normal Fly remote builder with Depot
disabled.

Previous release:

```text
Release ID: Nj7oGMlVVpZ7JTgpgJmGXmMR
Release version: 24
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT21JYQKQ1A81CHFRVHYDG7G
Created: 2026-06-01T16:53:25Z
```

New release:

```text
Release ID: 9zA0gKNwwbBAqT3B3ZB7Rlb6
Release version: 25
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT27GGPHJWE0T2JCQ21HNTHN
Created: 2026-06-01T18:37:17Z
```

Machine status after deploy:

```text
api:  version 25, iad, started, 1/1 checks passing
sshd: version 25, iad, started, 1/1 checks passing
```

## Health And Runtime Evidence

API health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

SSHD ingress:

```text
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
```

Runtime env from the API process, redacted by mode only:

```text
SNAILMAIL_ENV=staging
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
```

Deployed admin binary command discovery:

```text
snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode
```

This confirms the deployed `snailmail-admin` binary includes the Address
`structured-lob-proof` command. The command was not executed in this Platform
deploy slice.

## Guardrails

```text
Production resources created: no
Production DNS changed: no
Production secrets changed: no
Production payment settings changed: no
Provider secrets changed: no
Payment read model: order_attempt
Fulfillment provider: fake
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
Backfill --apply: no
Secrets exposed: no
```
