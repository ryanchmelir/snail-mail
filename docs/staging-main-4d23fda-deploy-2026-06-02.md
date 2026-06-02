# Staging Main 4d23fda Deploy - 2026-06-02

Status: current integrated `main` commit `4d23fda` deployed to
`snailmail-staging`; staging checks and the non-production Postgres store
contract passed.

This report records the staging deploy for `4d23fda` (`Merge TUI v28 launch QA
copy polish`). The release includes the support/admin surfaces for
customer-visible `mail_...` support lookup, address-validation support
summaries, pre-provider fulfillment cancellation, final public copy, and TUI
v28 polish.

Do not add secrets, invite codes, database URLs, raw Stripe Checkout URLs,
provider object IDs, checkout tokens, full addresses, or letter contents to
this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 4d23fda39a1be0a8ceb93cea610e864d57644b69
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

## Pre-Deploy Checks

```text
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
go test ./...: passed
go vet ./...: passed
```

The checked-in staging config still runs only the `api` and `sshd` process
groups. API remains the migration owner; `sshd` runs with
`SNAILMAIL_RUN_MIGRATIONS=false`.

No secret values were printed, recorded, changed, or committed.

## Deploy

Command:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling \
  --remote-only \
  --depot=false
```

Previous release:

```text
Release ID: 3Ao2wbV00g5oQUDOb1wqJ7Zoe
Release version: 28
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT4AET5R0E2KEMNCDC5DBJ3S
Created: 2026-06-02T14:07:07Z
```

New release:

```text
Release ID: YgoYklRLL8Xo3f0Bn8LkjOPJ
Release version: 29
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT4CSEWJ4NEKSGF79A31J860
Created: 2026-06-02T14:47:48Z
```

Machine status after deploy:

```text
api:  version 29, iad, started, 1/1 checks passing
sshd: version 29, iad, started, 1/1 checks passing
```

## Health, Public Web, And SSH Evidence

API health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

Public pages:

```text
/: 200
/pricing: 200
/faq: 200
/support: 200
/privacy: 200
/terms: 200
```

SSHD TCP ingress:

```text
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
```

Public SSH auth-boundary probe with a disposable redacted username:

```text
Remote protocol version 2.0, remote software version Go
SSH2_MSG_KEXINIT sent
SSH2_MSG_KEXINIT received
Server host key: ssh-ed25519 SHA256:56zWYgZF5AS15Nl2PMwr6OYUn6iLi8rdHk16USjpV0U
Authentications that can continue: publickey
invite-redacted@snailmail-staging.fly.dev: Permission denied (publickey).
```

This confirms public TCP on port `23234` reached the Go/Wish SSH auth
boundary before expected auth rejection.

## Runtime Posture

Runtime env from the API process, redacted by mode only:

```text
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_DATABASE_URL_PRESENT=true
```

## Support/Admin Surface Evidence

The deployed `snailmail-admin` binary exposes the new support lookup command:

```text
snailmail-admin payments orders support-lookup --mail-ref mail_XXXXX [--receipt-email EMAIL] [--around RFC3339] [--window 24h]
```

The deployed `snailmail-admin` binary exposes the pre-provider fulfillment
cancel command:

```text
snailmail-admin fulfillment submissions cancel-before-submission [--order-id ID|--submission-id ID] [--dry-run|--apply --confirm-pre-provider-cancel]
```

No support lookup against customer data was run in this deploy slice, and no
cancel apply command was run.

## Non-Production Postgres Contract Target

Approved target class: local/disposable Postgres database, per
`docs/postgres-smoke-test.md` and
`docs/lob-address-validation-target-evidence-2026-05-31.md`.

Target used:

```text
Container: snail-mail-postgres-1
Image: postgres:16
Scratch database: snailmail_contract_20260602_4d23fda
Database URL: redacted; not recorded
Production/staging data touched: no
```

This scratch database was created inside the repo's local Docker Postgres
service specifically for the contract run. The live staging app database was
not used because the Postgres store contract truncates application tables.

Contract command, with `SNAILMAIL_TEST_DATABASE_URL` redacted:

```bash
SNAILMAIL_TEST_DATABASE_URL="<redacted local Docker scratch Postgres URL>" \
  go test -v ./internal/storage/postgres -run TestStoreContractPostgres -count=1
```

Result:

```text
TestStoreContractPostgres: PASS
identity_lifecycle: PASS
invite_lifecycle: PASS
draft_lifecycle: PASS
contact_lifecycle: PASS
structured_address_fields: PASS
return_address_lifecycle: PASS
address_validation_lifecycle: PASS
address_validation_usage: PASS
letter_events: PASS
rendered_artifact_lifecycle: PASS
payment_intent_lifecycle: PASS
mail_order_and_payment_attempt_lifecycle: PASS
fulfillment_submission_lifecycle: PASS
cross-user_draft_overwrite_rejected: PASS
cross-user_letter_overwrite_rejected: PASS
```

The scratch target remains local/non-production and can be dropped after
Address has accepted the recorded contract evidence.

## Guardrails

```text
Production resources created: no
Production DNS changed: no
Production secrets changed: no
Production payment settings changed: no
Provider secrets changed: no
Payment read model: order_attempt
Address validation provider: lob
Lob key mode: test
Stripe key mode: test
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
Support cancel --apply: no
Backfill --apply: no
Secrets exposed: no
```
