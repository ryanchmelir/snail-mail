# Staging Main d3d0513 Deploy - 2026-06-02

Status: current integrated `main` commit `d3d0513` deployed to
`snailmail-staging`; staging checks passed.

This report records the staging deploy for `d3d0513` (`Move checkout preview
link into Stripe`). The release keeps the first-party preview route available
while moving the customer-facing exact PDF preview link into hosted Stripe
Checkout copy.

Do not add secrets, invite codes, database URLs, raw Stripe Checkout URLs,
provider object IDs, checkout tokens, full addresses, PDF bytes, or letter
contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: d3d05133c18186bed206a27fb6c0ea7aa46e4036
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
Release ID: p2xOXzMKKYnx1C1aRBjL4ZDl
Release version: 35
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT51DT18MJQDZJ4JRE7JF4SR
Created: 2026-06-02T20:48:28Z
```

New release:

```text
Release ID: OPOl42Nkk3GOmHnJwzlvPngLv
Release version: 36
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT53D6ZSVYB71BHR8FQS60JA
Created: 2026-06-02T21:23:05Z
```

Machine status after deploy:

```text
api:  version 36, iad, started, 1/1 checks passing
sshd: version 36, iad, started, 1/1 checks passing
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

The deployed source includes these commits immediately before `d3d0513`:

```text
d3d0513 Move checkout preview link into Stripe
491939d Record private production proof blockers
6d901c2 Add staging checkout PDF preview proof v35
fff2095 Record staging deploy for main 5291e87
```

Focused repo evidence:

```text
docs/stripe-checkout-preview-link-proof-plan-2026-06-02.md: proof plan exists for hosted Stripe Checkout preview-link placement
docs/staging-checkout-pdf-preview-proof-v35-2026-06-02.md: v35 preview proof exists
```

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
PDF bytes fetched or recorded: no
Checkout token recorded: no
submit-lob-test run: no
Support cancel --apply: no
Backfill --apply: no
Secrets exposed: no
```
