# Staging Email, Address Copy, And Saved Recipient Deploy - 2026-06-03

This report records the redacted staging deploy and verification for the
customer-email, customer-facing address-copy, and saved-recipient integration
slice. It does not record secrets, invite codes, database URLs, checkout URLs,
checkout tokens, provider object IDs, full addresses, letter bodies, raw logs,
or PDF bytes.

## Scope

- Fly app: `snailmail-staging`
- Base `main`: `860a537`
- Integrated source deployed: `f9025d9`
- Required source commits integrated:
  - Address `5f5d1c2`
  - Checkout/Web `07a4a7b`
  - Checkout/Web `7676903`
  - TUI `9f7388a`
- Production resources, DNS, provider modes, provider secrets, invite gate,
  and production live-send posture were not changed.

## Deploy Evidence

Fly config validation:

```text
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
```

Deploy command:

```text
flyctl deploy --config deploy/fly/staging/fly.toml --app snailmail-staging --strategy rolling --remote-only
```

Fly release:

```text
release_id: QgDeJ3o11V2D7fmmVk5Yk2pgJ
release_version: 42
release_status: complete
image: registry.fly.io/snailmail-staging:deployment-01KT761637YY5Z86RGHF68WQ75
```

Machine posture after deploy:

```text
app_status: deployed
api: started, HTTP check passing
sshd: started, TCP check passing
worker: started
worker_standby: stopped
```

## Health And Route Smoke

API health:

```text
GET /healthz: ok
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
tcp_connect snailmail-staging.fly.dev:23234: succeeded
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

Redacted runtime checks from the running API and worker processes:

```text
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_REQUIRE_INVITE=true
STRIPE_SECRET_KEY_MODE=test
LOB_API_KEY_MODE=test
```

Fulfillment queue and worker posture:

```text
snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 25
no fulfillment submissions matched

post_deploy_worker_logs:
panic=0
fatal=0
nonempty_error=0
worker_outcomes=4
submit_error_outcomes=0
claim_error_outcomes=0
```

This confirms the post-deploy worker loop is idle/healthy and has not left
pending or problem fulfillment rows behind. The previous full staging
payment-to-Lob-test auto-submit proof remains
`docs/fulfillment-staging-worker-auto-submit-proof-2026-06-03.md`.

## Customer Copy And Saved Recipient QA

Focused test coverage from `go test ./...` verifies the requested copy and
saved-recipient behavior:

```text
internal/tui/model_test.go:
  TestCustomerCopyHidesReceiptEmailAndRawAddressCheckLabels
  TestAddressCheckPreservesRecipientNameCasing
  TestSavedRecipientCreatedThenSafeStandardizedShowsChecked
  TestManualEditAfterSavedRecipientApplyPreventsSavedMutation

internal/app/stripe_checkout_test.go:
  TestStripeCheckoutProviderSetsCustomerEmailWhenValid
  TestStripeCheckoutProviderOmitsInvalidCustomerEmail
  TestStripeCheckoutProviderCreatesHostedSession
```

Acceptance mapping:

```text
customer-facing "receipt email" copy hidden: covered
customer-facing raw ready/needs-check address copy hidden: covered
address checked/not-checked customer copy: covered
sender/recipient name casing preserved through address check: covered
ctrl+s saved recipient becomes active draft source: covered
saved recipient gains reusable checked/standardized state after validation: covered
manual edit after saved-recipient apply clears saved source before validation: covered
Stripe Checkout receives customer_email for valid contact email: covered
Stripe Checkout omits payment_intent_data[receipt_email]: covered
```

Notes:

- Technical/admin support surfaces still include internal `receipt_email`
  terminology where they are explicitly reporting database fields or support
  filters. This slice removes customer-facing wording, not internal operator
  vocabulary.
- A fresh invite-gated paid staging order was not created in this slice. The
  existing local SSH key was recognized by the server but could not complete
  batch-mode auth in this environment, and this slice avoided changing invite
  secrets or consuming a disposable invite solely for proof generation. Current
  staging payment/fulfillment health was verified through deployed runtime
  posture, queue state, worker outcomes, and the existing full staging
  payment-to-fulfillment proof noted above.

## Local Verification

```text
git diff --check: passed
go test ./...: passed
go vet ./...: passed
```

## Follow-Ups

- If Product wants a fresh end-to-end UI proof for the Stripe email prefill
  specifically, run it with an owner-approved disposable staging invite and
  redact the checkout URL, checkout token, invite code, provider IDs, addresses,
  and letter body.
