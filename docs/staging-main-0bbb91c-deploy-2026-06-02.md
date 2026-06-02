# Staging Main 0bbb91c Deploy - 2026-06-02

Status: current integrated `main` commit `0bbb91c` deployed to
`snailmail-staging`; staging checks passed.

This report records the staging deploy for `0bbb91c` (`Merge TUI PDF preview
plan and arrow QA`). The release includes the first-party PDF preview route at
`/pay/{token}/preview`, TUI display of the exact PDF preview URL beside the
first-party payment link, and the TUI exact PDF preview plan docs.

Do not add secrets, invite codes, database URLs, raw Stripe Checkout URLs,
provider object IDs, checkout tokens, full addresses, PDF bytes, or letter
contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 0bbb91c19f2bdb0161b1627fed6b51a6dd91d15c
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
Release ID: xabBGzjKK3Ob0TaKx6kRQ0RgM
Release version: 30
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT4NQ16J0GVMT8AX193QXYPT
Created: 2026-06-02T17:23:44Z
```

New release:

```text
Release ID: JLxbo4k22JZxnTvvOPDxo7BY2
Release version: 31
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT4TGDG3MAK9FY0W496HVQHY
Created: 2026-06-02T18:47:33Z
```

Machine status after deploy:

```text
api:  version 31, iad, started, 1/1 checks passing
sshd: version 31, iad, started, 1/1 checks passing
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

## PDF Preview Route Evidence

Repository evidence at the deployed commit:

```text
docs/first-party-pdf-preview-surface.md: documents GET /pay/{token}/preview
docs/first-party-pdf-preview-surface.md: preview serves persisted rendered artifact bytes
docs/first-party-pdf-preview-surface.md: no-store/no-index/no-referrer/nosniff headers required
docs/first-party-pdf-preview-surface.md: successful previews use Content-Type application/pdf
docs/first-party-pdf-preview-surface.md: successful previews use inline filename stamps-letter-preview.pdf
docs/tui-exact-pdf-preview-plan.md: TUI exact PDF preview plan recorded
internal/api/server.go: registers GET /pay/{token}/preview
internal/tui/model.go: derives checkout preview URL by appending /preview
internal/tui/model_test.go: asserts Exact PDF preview appears beside the short checkout URL
```

Deployed invalid-preview-token probe:

```text
GET /pay/<redacted-invalid-token>/preview: 410
Cache-Control: no-store
X-Robots-Tag: noindex, nofollow, noarchive
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
Content-Type: text/html; charset=utf-8
```

The invalid-token probe verifies route/header posture without fetching a real
checkout PDF. Platform did not create a checkout, did not fetch PDF bytes, and
did not record any checkout token.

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
