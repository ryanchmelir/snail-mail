# Production Email, Address Copy, And Saved Recipient Deploy - 2026-06-03

This report records the redacted production deploy evidence for integrated
source commit `f9025d9`. It does not record secrets, invite codes, database
URLs, checkout URLs, checkout tokens, provider object IDs, full addresses,
letter bodies, raw logs, or PDF bytes.

## Scope

- Fly app: `snailmail-production`
- Canonical HTTPS host: `stamps.sh`
- Source commit deployed: `f9025d9`
- Previous production release: `v12`
- New production release: `v13`
- Included changes:
  - Address name preservation and saved-recipient update contract
  - Stripe Checkout `customer_email` prefill from contact email
  - TUI customer-facing address-copy cleanup
  - Saved-recipient active-source and update behavior

No production secrets, provider modes, invite secrets, DNS records, or
production live-send posture were changed in this slice. No production orders
were created and no invites were consumed.

## Deploy Evidence

Pre-deploy config validation:

```text
flyctl config validate --strict --config deploy/fly/production/fly.toml: passed
```

Deploy command:

```text
flyctl deploy --config deploy/fly/production/fly.toml --app snailmail-production --strategy rolling --remote-only
```

Fly release:

```text
release_id: GXmqla3JJGjmpFAX8wo1jbxAZ
release_version: 13
release_status: complete
image: registry.fly.io/snailmail-production:deployment-01KT76WSQ92QXMY4JWJC1GCT3X
```

Machine posture after deploy:

```text
app_status: deployed
api: started, HTTP check passing
sshd: started, TCP check passing
worker: started
worker_standby: stopped
```

## Production Smoke

API health:

```text
GET https://stamps.sh/healthz: ok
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

Public SSH ingress:

```text
tcp_connect stamps.sh:23234: succeeded
ssh_protocol: Go/Wish reached
ssh_auth_boundary: publickey auth rejected for redacted non-invite user
```

Invalid preview privacy posture:

```text
GET /pay/not-a-real-token/preview: 410
Cache-Control: no-store
X-Robots-Tag: noindex, nofollow, noarchive
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
```

## Runtime Posture

Redacted runtime checks from the running API process:

```text
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=true
SNAILMAIL_REQUIRE_INVITE=true
STRIPE_SECRET_KEY_MODE=test
LOB_API_KEY_MODE=live
```

Redacted runtime checks from the running worker process:

```text
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=true
STRIPE_SECRET_KEY_MODE=test
LOB_API_KEY_MODE=live
```

This matches the requested production posture: invite-gated, Stripe test mode,
Lob live mode, Lob fulfillment enabled, worker loop enabled, and live sends
enabled.

## Worker Logs

Aggregate post-deploy scan for the active worker machine:

```text
post_deploy_worker_logs:
total=15
panic=0
fatal=0
nonempty_error=0
worker_outcomes=2
submit_error_outcomes=0
claim_error_outcomes=0
```

Raw worker logs were not copied into this report.

## Local Verification

```text
git diff --check: passed
go test ./...: passed
go vet ./...: passed
```

## Notes

- Production remains reserved for owner-controlled use. This slice did not run
  the TUI, create a checkout, create a production order, or consume an invite.
- Staging remains the environment for team testing and repeatable UI/payment
  QA.
