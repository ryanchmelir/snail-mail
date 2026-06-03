# snail-mail

An SSH-only terminal UI that turns keystrokes into **real USPS mail**.

## What exists today

- SSH server powered by `charmbracelet/wish`
- Bubble Tea TUI with an app-style shell, top-level write/account/checkout
  tabs, compose flow, rendered preview, and payment review
- Initial domain/app layers for draft preview data and letter lifecycle state
- Storage interfaces plus an in-memory implementation for identity, drafts,
  letters, and events
- Initial Postgres schema and storage adapter for durable persistence
- SSH public-key fingerprint identity with local in-memory auto-enrollment and
  draft autosave
- Saved contact/address-book domain, app service, memory storage, and Postgres
  storage foundation
- Initial deterministic PDF render artifact with page count, word count, byte
  count, content hash, and terminal preview
- Immutable rendered artifact storage in memory and Postgres
- Price quote and durable fake payment-intent review flow with idempotency and
  webhook-style status ingestion
- Optional Stripe test-mode hosted Checkout creation behind the provider
  boundary
- HTTP API entrypoint with `POST /webhooks/stripe` for Stripe CLI/dashboard
  webhook delivery
- Fulfillment foundation with durable submissions/events, fake provider, Lob
  adapter, `POST /webhooks/lob`, and a gated worker entrypoint
- First-party checkout links at `/pay/{token}`, including token-specific
  Stripe success/cancel return URLs for coordinated checkout
- Terminal retry controls for failed, canceled, or expired checkout attempts,
  backed by the app-layer retry model
- Backend payment completion is wired through Stripe webhooks, and fulfillment
  can be queued/submitted through app services. The TUI final-send path is not
  fully wired yet; receipt email, return address UI, address validation, and
  full receipt/order views are still product gaps.

## Run locally

Prereqs:

- Go 1.23+

Then:

```bash
go mod download
go run .
```

In another terminal:

```bash
ssh -p 23234 localhost
```

To preview the current TUI, use `w` and `a` outside text fields to move between
write and account surfaces. Compose a longer letter and press `tab` through the
launch flow: sender, recipient, letter, review, then payment. Review is a compact
order confirmation with address state, page count, price, and the short mail
reference; Stripe Checkout owns exact letter preview. Press `enter payment` from
Review to create a payment intent. When connected with an SSH key, the payment
intent is persisted with the saved letter and rendered artifact. With
`SNAILMAIL_PAYMENT_PROVIDER=stripe`, the payment screen shows the first-party
short checkout link by default. Coordinated Stripe checkout uses token-specific
`/pay/{token}/success` and `/pay/{token}/cancel`
return URLs. Press `y` to request an OSC 52 clipboard copy, `R` to reveal the
raw provider fallback only if needed, and `r` to refresh payment/mail status.
When a checkout fails, is canceled, or expires, press `p` from the checkout
screen to create a fresh checkout link for the same letter. If you reconnect
and do not have a complete draft in progress, `c` resumes the latest open
hosted Checkout for your SSH identity. Pressing `w` from a sent checkout starts
a fresh letter instead of reusing the prior recipient or body.

The Account tab is a dashboard for the SSH identity: account/access state,
saved recipients, recent mail, and selected in-account detail. Use `tab` or
left/right to switch between recent mail and the address book. `enter` opens
the selected detail inside Account; `p` appears only when the selected order has
a relevant payment action such as continuing checkout or retrying payment.
During recipient compose, `ctrl+s` saves the current recipient through the app
contact service, and saved recipients can be applied from Write or reused from
Account.
Repeated saves of the same normalized recipient are treated as already saved,
and Account/recipient lists window around the selected row when there are more
than four entries. From Account, `e` edits the selected saved recipient through
the same app contact boundary.
See [`docs/tui-account-manual-qa.md`](docs/tui-account-manual-qa.md) for the
manual account/address-book QA script.

Local secrets can live in `.env.local`. The runtime loads `.env.local` before
`.env`, and neither file should be committed.

To run the webhook API locally:

```bash
go run ./cmd/snailmail-api
```

Then forward Stripe test webhooks to it:

```bash
stripe listen \
  --events checkout.session.completed,checkout.session.async_payment_succeeded,checkout.session.async_payment_failed,checkout.session.expired,payment_intent.succeeded,payment_intent.payment_failed,payment_intent.canceled,payment_intent.processing \
  --forward-to http://127.0.0.1:23235/webhooks/stripe
```

Use the `whsec_...` value printed by that command as `STRIPE_WEBHOOK_SECRET`.
The API and SSH app must use the same durable store for a webhook to find the
payment intent created by the TUI.

To run one fulfillment worker pass locally:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=true go run ./cmd/snailmail-worker
```

To run the same worker as an always-on loop:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=true \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true \
go run ./cmd/snailmail-worker
```

Fulfillment defaults to the fake provider. Lob test-mode submission requires
`SNAILMAIL_FULFILLMENT_PROVIDER=lob`, `LOB_API_KEY`, `SNAILMAIL_RETURN_NAME`,
and `SNAILMAIL_RETURN_ADDRESS`. Live Lob keys are blocked unless
`SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` is also set. The worker claims due
pending submissions with storage-backed leases, schedules retryable pending
errors with exponential backoff, and treats `submission_unknown` as
provider-reconciliation-first rather than automatically retrying. The app layer
has a manual unknown-recovery boundary and `snailmail-admin` exposes the
operator command after provider reconciliation. Loop mode uses
`SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS`, optional loop jitter,
worker-error backoff, and structured fulfillment alert log lines for unknown
submissions, retry exhaustion, worker errors, and repeated submit failures. Set
`SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook` plus the webhook URL to also route
redacted alert records to an HTTPS endpoint while preserving the log lines.

To list and recover unknown fulfillment submissions:

```bash
go run ./cmd/snailmail-admin fulfillment submissions list
go run ./cmd/snailmail-admin fulfillment submissions detail --submission-id fulfill_...
SNAILMAIL_FULFILLMENT_PROVIDER=lob LOB_API_KEY=test_... go run ./cmd/snailmail-admin fulfillment submissions inspect-provider --submission-id fulfill_...
go run ./cmd/snailmail-admin fulfillment submissions release-retry --submission-id fulfill_... --confirm-operator-reviewed --message "operator fixed provider/config issue"
go run ./cmd/snailmail-admin fulfillment unknown list
go run ./cmd/snailmail-admin fulfillment unknown release-retry --submission-id fulfill_... --confirm-no-provider-mail
go run ./cmd/snailmail-admin fulfillment unknown mark-failed --submission-id fulfill_... --message "provider reconciliation found no safe retry" --confirm-reconciled
```

To record support outcomes after an owner-approved refund, cancellation,
provider reconciliation, or manual-review decision without calling Stripe/Lob
or exposing sensitive provider/customer data:

```bash
go run ./cmd/snailmail-admin support outcomes record-refund --mail-ref mail_XXXXX --outcome refunded --reason-code duplicate_charge
go run ./cmd/snailmail-admin support outcomes record-cancellation --submission-id fulfill_... --outcome provider_cannot_cancel --reason-code provider_already_accepted --apply --confirm-record-outcome
go run ./cmd/snailmail-admin support outcomes record-manual-review --order-id order_... --outcome blocked --reason-code policy_review --apply --confirm-record-outcome
```

Dry-run is the default. See
[`docs/support-operational-outcome-recording.md`](docs/support-operational-outcome-recording.md)
for the redaction, idempotency, and non-goal contract.

To verify Lob test-mode fulfillment submission shape without enabling live
mail:

```bash
LOB_API_KEY=test_... \
SNAILMAIL_RETURN_NAME="Snail Mail" \
SNAILMAIL_RETURN_ADDRESS=$'1 Return Way\nNew York, NY 10001' \
go run ./cmd/snailmail-admin fulfillment lob verify-test-submit \
  --confirm-lob-test-mode
```

The command rejects live Lob keys, forces live sends off for the verification
path, submits only synthetic test data, and does not touch queued fulfillment
rows.

Live Lob sends are not approved yet. See the controlled readiness checklist for
the address-validation, alerting, pilot, and principal/product approval gates
that must be complete before `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` is used.

To verify Stripe credentials against the real test-mode API without charging a
card, run the opt-in Checkout smoke test:

```bash
set -a; source .env.local; set +a
SNAILMAIL_STRIPE_LIVE_SMOKE=true go test ./internal/app -run TestStripeCheckoutProviderLiveSmoke -count=1 -v
```

The local server accepts any SSH public key and uses its SHA256 fingerprint as a
temporary account identity. If your SSH client has no key to offer, create one
with `ssh-keygen -t ed25519`.

For optional local/operator access-code gating:

```bash
SNAILMAIL_REQUIRE_INVITE=true SNAILMAIL_INVITE_CODES=abc123 go run .
ssh -p 23234 invite-abc123@localhost
```

### Config

Optional environment variables:

- `SNAILMAIL_HOST` (default `0.0.0.0`)
- `SNAILMAIL_PORT` (default `23234`)
- `SNAILMAIL_API_HOST` (default `127.0.0.1`)
- `SNAILMAIL_API_PORT` (default `23235`)
- `SNAILMAIL_PUBLIC_BASE_URL` (default `http://127.0.0.1:23235`; used for
  Stripe Checkout return URLs and first-party checkout links)
- `SNAILMAIL_STORAGE` (`memory` or `postgres`; defaults to `postgres` when a
  database URL is present, otherwise `memory`)
- `SNAILMAIL_DATABASE_URL` or `DATABASE_URL` for Postgres
- `SNAILMAIL_RUN_MIGRATIONS` (default `true` for Postgres)
- `SNAILMAIL_MIGRATIONS_DIR` (default `migrations`)
- `SNAILMAIL_REQUIRE_INVITE` (default `false`; optional local/operator access
  gate, not the product launch model)
- `SNAILMAIL_INVITE_CODES` (comma-separated one-time access codes bootstrapped
  into storage)
- `SNAILMAIL_PAYMENT_PROVIDER` (`fake` or `stripe`; default `fake`)
- `STRIPE_SECRET_KEY` (required when `SNAILMAIL_PAYMENT_PROVIDER=stripe`)
- `STRIPE_WEBHOOK_SECRET` (required for Stripe webhook verification)
- `STRIPE_CHECKOUT_SUCCESS_URL` and `STRIPE_CHECKOUT_CANCEL_URL` (optional
  provider-level fallback return pages; coordinated Stripe checkout overrides
  these per Session with `/pay/{token}/success` and `/pay/{token}/cancel`)
- `SNAILMAIL_CHECKOUT_LINK_SECRET` (used to derive first-party checkout-link
  tokens; local development has a fallback, but non-local
  `SNAILMAIL_PUBLIC_BASE_URL` values and production-like envs require a unique
  non-development value)
- `SNAILMAIL_FULFILLMENT_PROVIDER` (`fake` or `lob`; default `fake`)
- `SNAILMAIL_FULFILLMENT_ENABLED` (default `false`; required before the worker
  submits pending fulfillment records)
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS` (default `false`; required before live Lob
  keys can submit physical mail)
- `SNAILMAIL_FULFILLMENT_WORKER_LIMIT` (default `25`)
- `SNAILMAIL_FULFILLMENT_WORKER_OWNER` (default `worker`; stored on leases)
- `SNAILMAIL_FULFILLMENT_LEASE_SECONDS` (default `120`)
- `SNAILMAIL_FULFILLMENT_RETRY_BASE_SECONDS` (default `60`)
- `SNAILMAIL_FULFILLMENT_RETRY_MAX_SECONDS` (default `3600`)
- `SNAILMAIL_FULFILLMENT_RETRY_MAX_ATTEMPTS` (default `6`; exhausted retries
  move to operator review instead of terminal failure)
- `SNAILMAIL_FULFILLMENT_WORKER_LOOP` (default `false`; keeps one-shot mode
  unless explicitly enabled)
- `SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS` (default `60`)
- `SNAILMAIL_FULFILLMENT_WORKER_LOOP_JITTER_SECONDS` (default `0`)
- `SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_BASE_SECONDS` (default `60`)
- `SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_MAX_SECONDS` (default `300`)
- `SNAILMAIL_FULFILLMENT_ALERT_SUBMIT_ERROR_RUNS` (default `3`)
- `SNAILMAIL_FULFILLMENT_ALERT_SINK` (`log` or `webhook`; default `log`.
  `webhook` still keeps structured log delivery and also posts redacted alerts
  to the configured HTTPS URL)
- `SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL` (required when alert sink is
  `webhook`)
- `SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN` (optional Bearer token for the
  alert webhook)
- `SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS` (default `5`)
- `LOB_API_KEY` (required when `SNAILMAIL_FULFILLMENT_PROVIDER=lob`)
- `LOB_API_BASE_URL` (optional; defaults to Lob's production API and is useful
  for local tests)
- `LOB_WEBHOOK_SECRET` (required for Lob webhook verification)
- `SNAILMAIL_RETURN_NAME` and `SNAILMAIL_RETURN_ADDRESS` (required for Lob
  submission and Lob test-mode verification)

The server stores an SSH host key at `.ssh/snailmail_ed25519` (created by Wish on first run).

## Next slices (suggested)

- Delivered Slack/PagerDuty/email alert sinks for fulfillment worker alerts
- Save recipients from compose into contacts and add full receipt/order views
- Fulfillment queue/submission commands surfaced through app services
- Address validation and correction before fulfillment
- Public launch hardening for the irreversible path

## Product and architecture direction

See [`docs/product-architecture-direction.md`](docs/product-architecture-direction.md)
for the production thesis, UX principles, current prototype assessment, and
recommended architecture path.

See [`docs/web-checkout-bridge-architecture.md`](docs/web-checkout-bridge-architecture.md)
for the short checkout URL and future web/API checkout bridge direction.

See [`docs/lob-fulfillment-slice-plan.md`](docs/lob-fulfillment-slice-plan.md)
for the fulfillment/Lob integration slice plan.

See [`docs/lob-test-mode-fulfillment-verification.md`](docs/lob-test-mode-fulfillment-verification.md)
for the safe Lob test-mode submission runbook.

See [`docs/fulfillment-live-send-readiness-checklist.md`](docs/fulfillment-live-send-readiness-checklist.md)
for the gated checklist that must be completed before any live Lob send.

See [`docs/fulfillment-live-send-preflight-runbook-2026-05-30.md`](docs/fulfillment-live-send-preflight-runbook-2026-05-30.md)
for the exact operator preflight commands to run before requesting a controlled
live-send pilot.

See [`docs/fulfillment-alert-routing-decision.md`](docs/fulfillment-alert-routing-decision.md)
for the routed-alert versus log-only pilot exception decision.

See [`docs/fulfillment-worker-operations.md`](docs/fulfillment-worker-operations.md)
for worker lease, retry, and `submission_unknown` recovery policy.

See [`docs/fulfillment-unknown-recovery.md`](docs/fulfillment-unknown-recovery.md)
for the provider-reconciliation-first recovery boundary.

See [`docs/agent-welcome-and-role-handoff.md`](docs/agent-welcome-and-role-handoff.md)
for the two-agent role split and onboarding assignments.

See [`docs/integration-review-2026-05-29.md`](docs/integration-review-2026-05-29.md)
for the combined checkout-bridge/fulfillment review and future branch policy.

See [`docs/worktree-operating-model.md`](docs/worktree-operating-model.md) for
the branch/worktree rules and immediate assignments for parallel agents.

See [`docs/project-context.md`](docs/project-context.md) for current product
decisions, principal defaults, deployment direction, and next-slice context.

See [`docs/postgres-smoke-test.md`](docs/postgres-smoke-test.md) for running the
durable storage path locally.

See [`docs/staging-release-foundation.md`](docs/staging-release-foundation.md)
for the minimum staging target, environment requirements, and Web Checkout
backfill dry-run path.

See [`CHANGELOG.md`](CHANGELOG.md) for brief change history.
