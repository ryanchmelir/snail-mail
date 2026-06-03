# Production Live-Send Runtime Deploy - 2026-06-03

## Summary

Deployed the owner-approved production runtime posture to
`snailmail-production` for the invite-gated owner proof. Production now uses
Lob for address validation and live fulfillment, runs a production fulfillment
worker loop, and keeps Stripe in test mode by secret.

AI agents and engineers must continue to use staging for testing. Production is
reserved for owner-controlled real-letter use.

## Release

```text
app: snailmail-production
release_version: 11
release_id: Z960BNMooxl63u8xyDNYo24kB
image: registry.fly.io/snailmail-production:deployment-01KT70Y92FGRRTA3N1FAWY4DNA
api_machine: started, 1/1 checks passing
sshd_machine: started, 1/1 checks passing
worker_machine: started
worker_standby: stopped
```

## Runtime Posture

Verified from the deployed API process:

```text
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_REQUIRE_INVITE=true
STRIPE_SECRET_KEY_MODE=test
LOB_API_KEY_MODE=live
STRIPE_WEBHOOK_SECRET=present
LOB_WEBHOOK_SECRET=present
```

Verified from the deployed worker process:

```text
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_WORKER_OWNER=production-lob-worker
LOB_API_KEY_MODE=live
```

## Verification

Local checks before deploy:

```text
flyctl config validate --strict --config deploy/fly/production/fly.toml: passed
git diff --check: passed
go test ./...: passed
go vet ./...: passed
```

Production smoke after deploy:

```text
https://stamps.sh/healthz: ok
public pages /, /pricing, /faq, /support, /privacy, /terms: 200
/favicon.svg: 200
/site.webmanifest: 200
stamps.sh:23234: TCP succeeded
fulfillment submissions pending/submitted/accepted/problem list: no matches
worker log: claimed=0 submitted=0 submit_errors=0
```

Production invite-secret update after deploy:

```text
SNAILMAIL_INVITE_CODES: present
owner_proof_invite_code_present: true
release_version_after_secret_update: 10
api_machine: started, 1/1 checks passing
sshd_machine: started, 1/1 checks passing
worker_machine: started
```

The invite value is intentionally not recorded in this repository.

Final icon-asset deploy after the invite update:

```text
release_version_after_icon_deploy: 11
/favicon.svg: 200
/favicon.ico: 200
/apple-touch-icon.png: 200
/icon-192.png: 200
/icon-512.png: 200
/brand/stamps-stripe-icon.png: 200
/site.webmanifest: 200
worker log: claimed=0 submitted=0 submit_errors=0
```

## Owner Proof Rule

The owner may send one production letter through the normal app flow while the
invite gate remains enabled and Stripe remains in test mode. That flow should
create a paid order, queue one Lob fulfillment submission, and allow the
production worker to submit the live Lob letter.

Do not have AI agents or engineers create production orders. Use staging for
all test traffic.
