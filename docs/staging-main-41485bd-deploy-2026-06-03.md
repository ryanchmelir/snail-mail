# Staging Main 41485bd Deploy - 2026-06-03

Status: current integrated `main` commit `41485bd` deployed to
`snailmail-staging`; staging checks passed.

This report records the staging deploy for `41485bd` (`Finalize launch write
flow`). The release includes the finalized TUI launch Write flow,
Stripe-owned `Letter Preview`, production public route smoke coverage, address
Postgres regression evidence, Web Checkout v37 preview proof evidence, and
Launch Ops refined private-proof blockers.

Do not add secrets, invite codes, database URLs, raw Stripe Checkout URLs,
provider object IDs, checkout tokens, full addresses, PDF bytes, or letter
contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 41485bd6611cddb469edcd8723f9db194bca02cf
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
Release ID: Nj7oGMlVVpZ7JTo2Q8A8PpVK
Release version: 37
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT5FYDVP84ASHKJTMEE1G4A8
Created: 2026-06-03T01:02:12Z
```

New release:

```text
Release ID: nRqjnzJmmaOq8HpKjAQz9oyp5
Release version: 38
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT5J276Z0Q0MTHKSWMN7Z51X
Created: 2026-06-03T01:39:12Z
```

Machine status after deploy:

```text
api:  version 38, iad, started, 1/1 checks passing
sshd: version 38, iad, started, 1/1 checks passing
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

## Preview Route Evidence

Required deployed probe:

```text
GET /pay/not-a-real-token/preview: 410
Cache-Control: no-store
Content-Type: text/html; charset=utf-8
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
X-Robots-Tag: noindex, nofollow, noarchive
Unavailable/expired copy: present
```

This probe verifies the deployed preview route's unavailable/expired posture
without creating a checkout, fetching PDF bytes, or recording a real checkout
token.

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

## Release Content Evidence

The deployed source includes these commits immediately before `41485bd`:

```text
41485bd Finalize launch write flow
1f0c6e7 Record staging checkout preview proof
bb416f9 Record address Postgres regression evidence
6ef50db Add production public route smoke coverage
20e35d2 Refine private proof gate evidence
6a7c524 Record staging deploy for main 1db209d
```

Focused repo evidence:

```text
internal/tui/model.go: finalized launch Write flow changes are present
internal/tui/model_test.go: launch Write flow coverage is present
docs/tui-account-manual-qa.md: Write flow QA notes are present
internal/app/stripe_checkout.go: hosted Stripe Checkout owns Letter Preview copy
internal/app/stripe_checkout_test.go: Letter Preview custom text coverage is present
internal/api/server_test.go: production public route smoke coverage is present
docs/address-postgres-regression-evidence-2026-06-03.md: address Postgres regression evidence exists
docs/staging-stripe-checkout-preview-link-proof-1db209d-2026-06-02.md: Web Checkout v37 preview proof exists
docs/product-architecture-direction.md: refined private-proof blockers exist
```

## Guardrails

```text
Production resources created: no
Production DNS changed: no
Production secrets changed: no
Production payment settings changed: no
Provider secrets changed: no
Runtime code/config edited by Platform in this deploy-evidence slice: no
Provider behavior edited by Platform in this deploy-evidence slice: no
Payment read model: order_attempt
Address validation provider: lob
Lob key mode: test
Stripe key mode: test
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
PDF bytes fetched or recorded: no
Checkout token recorded: no
submit-lob-test run: no
Support cancel --apply: no
Backfill --apply: no
Secrets exposed: no
```
