# Staging Main 90a9774 Deploy - 2026-05-31

Status: current `main` commit `90a9774` deployed to `snailmail-staging`;
staging checks passed.

This report records the staging deploy/update after the Address, Fulfillment,
Web Checkout, and Public Web merges advanced `main`. Do not add secrets,
invite codes, database URLs, raw Stripe URLs, provider object IDs, full
addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org slug: stamps-sh
Region: iad
Reviewed main commit: 90a9774819035c487fd219fd05bcb287e4db1e72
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

## Deploy

Command:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

Previous release:

```text
Release ID: nRqjnzJmmaOq8HpynyJoAwK5V
Release version: 9
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSXK9M1HJMWJV1CH5M3E0BED
```

New release:

```text
Release ID: A4VqvYA66NGVkHg33Kxk6vx7Q
Release version: 10
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSXQF9E25WSQTZEJPD65E38F
Created: 2026-05-31T00:39:34Z
```

Machine status after deploy:

```text
api:  version 10, iad, started, 1/1 checks passing
sshd: version 10, iad, started, 1/1 checks passing
```

Staging still has dedicated public ingress for raw SSH/TCP:

```text
IPv4: 137.66.13.150, dedicated
IPv6: 2a09:8280:1::11d:4c50:0, dedicated
```

## API And Public Web Checks

Health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

Public routes:

```text
/: status=200, title=stamps.sh - Real mail, sent like code.
/pricing: status=200, title=Pricing - stamps.sh
/faq: status=200, title=FAQ - stamps.sh
/support: status=200, title=Support - stamps.sh
/privacy: status=200, title=Privacy - stamps.sh
/terms: status=200, title=Terms - stamps.sh
/payments/stripe/success: status=200, title=Payment Received - stamps.sh
/payments/stripe/cancel: status=200, title=Payment Canceled - stamps.sh
```

No checkout token or raw Stripe Checkout URL was requested or recorded.

## SSH/TUI Ingress Check

Public SSH diagnostic used a temporary disposable key and a fake
invite-shaped username. It intentionally did not consume or expose a real
invite code.

Observed result:

```text
ssh -vvv -tt -p 23234 invite-<redacted>@snailmail-staging.fly.dev true
public_ssh_rc=255
Connecting to snailmail-staging.fly.dev [137.66.13.150] port 23234.
Connection established.
Remote protocol version 2.0, remote software version Go
SSH2_MSG_KEXINIT received
SSH2_MSG_SERVICE_ACCEPT received
Permission denied (publickey).
```

Conclusion: public SSH reaches the Go/Wish SSH server and auth path after the
deploy. A full TUI render was not attempted in this platform smoke because that
would require using an owner/operator invite code.

## Stripe Webhook Config

Stripe endpoint scan:

```text
matching_endpoints=1
livemode=false
status=enabled
event_count=8
```

Fly secret names checked without revealing values:

```text
SNAILMAIL_DATABASE_URL: deployed
SNAILMAIL_CHECKOUT_LINK_SECRET: deployed
STRIPE_SECRET_KEY: deployed
STRIPE_WEBHOOK_SECRET: deployed
SNAILMAIL_INVITE_CODES: deployed
```

Runtime Stripe mode and payment read-model check from the API Machine:

```text
stripe_key_mode=test
stripe_webhook_secret=configured
payment_provider=stripe
payment_read_model=legacy_default
```

`SNAILMAIL_PAYMENT_READ_MODEL` is not set to `order_attempt`; no payment
read-model flip was enabled in this deploy.

No synthetic Stripe webhook or checkout was created in this deploy/update
slice.

## Fulfillment Guardrails

Runtime guardrail check from the API Machine:

```text
fulfillment_enabled=false
live_sends=false
worker_loop=false
fulfillment_provider=fake
address_provider=fake
```

Fly status shows only the `api` and `sshd` process groups running. No worker
loop was started.

```text
Production resources created: no
Worker loop enabled: no
Fulfillment enabled: no
Live Lob sends enabled: no
Payment read-model flip: no
Backfill --apply: no
Secrets exposed: no
```

## Handoff

Staging is updated to current `main` commit `90a9774` and ready for Web
Checkout, TUI, Address, Fulfillment, and Public Web staging smoke work that
respects the guardrails above. Any fresh Stripe checkout proof should create a
new checkout and preserve a separate redacted proof report.
