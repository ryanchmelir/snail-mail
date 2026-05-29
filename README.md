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
- Backend payment completion is wired through Stripe webhooks; final mail
  submission is currently **stubbed**. The TUI can refresh/resume hosted
  Checkout and show basic account history, but receipt email, return address,
  address validation, payment retry, and fulfillment are not fully wired yet.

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

To preview the current TUI, use `w`, `a`, and `c` outside text fields to move
between write, account, and checkout surfaces. Compose a longer letter and
advance to preview; the preview shows PDF artifact metadata, generated page
text, and a price quote. Use left/right arrows to move between pages, then
`ctrl+s` to review and `ctrl+s` again to create a payment intent. When connected
with an SSH key, the payment intent is persisted with the saved letter and
rendered artifact. With `SNAILMAIL_PAYMENT_PROVIDER=stripe`, the checkout screen
includes a hosted Stripe Checkout URL; press `r` on the checkout screen to
refresh payment status. If you reconnect and do not have a complete draft in
progress, `c` resumes the latest open hosted Checkout for your SSH identity.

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

To verify Stripe credentials against the real test-mode API without charging a
card, run the opt-in Checkout smoke test:

```bash
set -a; source .env.local; set +a
SNAILMAIL_STRIPE_LIVE_SMOKE=true go test ./internal/app -run TestStripeCheckoutProviderLiveSmoke -count=1 -v
```

The local server accepts any SSH public key and uses its SHA256 fingerprint as a
temporary account identity. If your SSH client has no key to offer, create one
with `ssh-keygen -t ed25519`.

For invite-gated local access:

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
  Stripe Checkout return URLs)
- `SNAILMAIL_STORAGE` (`memory` or `postgres`; defaults to `postgres` when a
  database URL is present, otherwise `memory`)
- `SNAILMAIL_DATABASE_URL` or `DATABASE_URL` for Postgres
- `SNAILMAIL_RUN_MIGRATIONS` (default `true` for Postgres)
- `SNAILMAIL_MIGRATIONS_DIR` (default `migrations`)
- `SNAILMAIL_REQUIRE_INVITE` (default `false`)
- `SNAILMAIL_INVITE_CODES` (comma-separated one-time invite codes bootstrapped
  into storage)
- `SNAILMAIL_PAYMENT_PROVIDER` (`fake` or `stripe`; default `fake`)
- `STRIPE_SECRET_KEY` (required when `SNAILMAIL_PAYMENT_PROVIDER=stripe`)
- `STRIPE_WEBHOOK_SECRET` (required for Stripe webhook verification)
- `STRIPE_CHECKOUT_SUCCESS_URL` and `STRIPE_CHECKOUT_CANCEL_URL` (optional
  overrides for hosted Checkout return pages)

The server stores an SSH host key at `.ssh/snailmail_ed25519` (created by Wish on first run).

## Next slices (suggested)

- Hosted browser payment completion flow from the TUI
- Address validation and correction UX
- Idempotent final send submission
- Integrate a mail provider, likely Lob first
- Invite creation and mailed invite fulfillment

## Product and architecture direction

See [`docs/product-architecture-direction.md`](docs/product-architecture-direction.md)
for the production thesis, UX principles, current prototype assessment, and
recommended architecture path.

See [`docs/project-context.md`](docs/project-context.md) for current product
decisions, principal defaults, deployment direction, and next-slice context.

See [`docs/postgres-smoke-test.md`](docs/postgres-smoke-test.md) for running the
durable storage path locally.

See [`CHANGELOG.md`](CHANGELOG.md) for brief change history.
