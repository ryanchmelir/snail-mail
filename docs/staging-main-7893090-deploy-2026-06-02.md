# Staging Main 7893090 Deploy - 2026-06-02

Status: current integrated `main` commit `7893090` deployed to
`snailmail-staging`; staging checks passed.

This report records the staging deploy for `7893090` (`Record PDF preview
product decision`). The release includes the Account sender-profile arrow
navigation fix, repo-owned deterministic Lob PDF rendering,
`address_placement=top_first_page`, body-only PDF artifacts with a first-page
Lob address/window/barcode reserve, and the PDF preview product decision in
`docs/lob-letter-rendering-contract.md`.

Do not add secrets, invite codes, database URLs, raw Stripe Checkout URLs,
provider object IDs, checkout tokens, full addresses, or letter contents to
this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 789309065b80907335c5cfe4eb47f82287fcfaeb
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
Release ID: YgoYklRLL8Xo3f0Bn8LkjOPJ
Release version: 29
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT4CSEWJ4NEKSGF79A31J860
Created: 2026-06-02T14:47:48Z
```

New release:

```text
Release ID: xabBGzjKK3Ob0TaKx6kRQ0RgM
Release version: 30
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT4NQ16J0GVMT8AX193QXYPT
Created: 2026-06-02T17:23:44Z
```

Machine status after deploy:

```text
api:  version 30, iad, started, 1/1 checks passing
sshd: version 30, iad, started, 1/1 checks passing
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

## Lob PDF Rendering Evidence

Repository evidence at the deployed commit:

```text
docs/lob-letter-rendering-contract.md: PDF preview product decision recorded
docs/lob-letter-rendering-contract.md: deterministic app-generated PDF is the launch recommendation
docs/lob-letter-rendering-contract.md: PDF body is user letter content only
docs/lob-letter-rendering-contract.md: first page reserves 3.5 inches for Lob address/window/barcode area
docs/lob-letter-rendering-contract.md: fulfillment sends address_placement=top_first_page explicitly
docs/lob-letter-rendered-proof-2026-06-02.md: Lob rendered proof record exists
internal/render/pdf_test.go: first-page reserve and body-safe coordinate coverage exists
```

The deployed `snailmail-admin` binary still exposes the Lob test-mode submit
diagnostic command:

```text
snailmail-admin fulfillment submissions submit-lob-test --submission-id ID --confirm-lob-test-mode
```

No `submit-lob-test` command was run in this deploy slice. No live Lob send was
enabled or executed.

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
submit-lob-test run: no
Support cancel --apply: no
Backfill --apply: no
Secrets exposed: no
```
