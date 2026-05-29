# Snail Mail Project Context

This document stores the current product decisions and operating assumptions so
future work can resume without reconstructing the whole conversation.

## Current Product Shape

- Working concept: an SSH TUI for sending real personal letters through
  USPS-compatible fulfillment.
- Working positioning: "Real mail, sent like code."
- Product/domain naming: `stamps.sh` is available and plausible, but not final.
- Initial audience: developers attracted by novelty, taste, and terminal-native
  workflows; personal mail is the first real use case.
- Launch style: invite-only.
- Signature launch loop: invites are delivered by mail, initiated from the
  terminal.
- Payment default: Stripe.
- Mail provider default: Lob, unless evaluation reveals a better fit.

## Principal Defaults

- Keep Go, Wish, Bubble Tea, and Lip Gloss for the flagship SSH experience.
- Build a modular monolith first: one codebase, clear internal boundaries,
  multiple entrypoints as needed.
- Keep business truth outside the TUI. The TUI should call application services;
  payment, rendering, fulfillment, persistence, and lifecycle state should live
  behind tested domain boundaries.
- Use fake providers before real providers so Stripe and Lob integrations can be
  tested without moving money or mail.
- Treat privacy as table stakes, not the lead marketing angle. The product can
  feel cool and personal while still redacting logs, encrypting sensitive data,
  and giving users clear archive/delete controls.

## Deployment Recommendation

Default to Fly.io for the first production architecture unless a later
constraint changes the decision.

Why:

- SSH/TCP services fit Fly better than platforms focused only on HTTP apps.
- Go binaries, workers, and webhook/API processes can deploy cleanly.
- Private networking is useful once the SSH app, worker, API, Postgres, and
  Redis/queue live as separate processes.
- It supports small, invite-only beta economics without overbuilding.

Likely early topology:

- `snailmail-sshd`: public SSH endpoint.
- `snailmail-api`: HTTPS endpoint for payment and fulfillment webhooks.
- `snailmail-worker`: rendering, payment reconciliation, fulfillment jobs.
- Postgres: primary durable store.
- Redis or Postgres-backed queue: choose when the job semantics are clearer.
- Object storage: encrypted rendered artifacts and previews.

Re-evaluate before public launch if operational needs, compliance needs, or unit
economics point elsewhere.

## Data Posture

Privacy is not expected to be the main sales angle, but the system still handles
private words, physical addresses, and payments.

Recommended default:

- Drafts are persisted so disconnects are survivable.
- Sent letters keep immutable metadata, lifecycle events, and the approved
  artifact while the user wants an archive.
- Users can delete archived content.
- Logs never contain full addresses or letter bodies.
- Payment data stays with Stripe.
- Future retention controls can be a user setting, not a launch blocker.

## Completed Slices

Slice 0: prototype stabilization.

- Fixed obvious TUI behavior bugs.
- Added focused interaction tests.
- Started durable repo context docs and changelog.

Slice 1: small domain core.

- Added `internal/domain` with address normalization, letter drafts, and
  lifecycle state transition validation.
- Added `internal/app` with the compose preview use case.
- Wired the TUI preview to application data instead of local string trimming.
- Added a required-fields gate before the stub send action.

Slice 2: persistence and identity foundation.

- Added user and SSH identity domain primitives.
- Added draft, letter, and mail event domain primitives.
- Added a `storage.Store` boundary for users, SSH identities, drafts, letters,
  and events.
- Added an in-memory storage implementation with tests for identity lookup,
  revocation, draft updates, event listing, and cross-user overwrite protection.
- Wired the live SSH server to accept public-key authentication, derive the
  SHA256 key fingerprint, and auto-enroll a volatile user in memory.
- Added draft autosave from the TUI through `app.DraftService`.
- Added `migrations/0001_initial.sql` for users, SSH identities, drafts,
  letters, and mail events.
- Added `internal/storage/postgres` as a `database/sql` implementation of
  `storage.Store`.
- Added configurable runtime storage: `memory` for local/dev and `postgres`
  when `SNAILMAIL_DATABASE_URL` or `DATABASE_URL` is configured.
- Added startup migrations for Postgres via `SNAILMAIL_RUN_MIGRATIONS`.
- Added durable invite records. `SNAILMAIL_INVITE_CODES` are bootstrapped into
  storage as one-time codes.
- Added invite-code gating: when `SNAILMAIL_REQUIRE_INVITE=true`, unknown SSH
  keys must use an unclaimed invite code as the SSH username. The first
  successful session claims the invite; known keys can reconnect without it.
- Added a reusable storage contract test suite. Memory runs it by default;
  Postgres runs the same suite when `SNAILMAIL_TEST_DATABASE_URL` is configured.
- Added `docker-compose.yml` and `docs/postgres-smoke-test.md` for local durable
  storage smoke tests.
- Ran the Postgres storage contract suite against the local Docker Postgres
  container successfully.

Slice 3: rendering foundation.

- Added `internal/render` with deterministic text layout and PDF artifact
  generation: format, page count, word count, character count, byte count,
  content hash, preview pages, and PDF bytes.
- Wired compose preview and TUI preview to render PDF artifact metadata instead
  of body echoing.
- Added immutable rendered artifact domain/storage primitives with in-memory and
  Postgres implementations, including PDF bytes and terminal preview lines.
- Added `app.RenderService` so payment and fulfillment work can depend on a
  persisted artifact boundary instead of direct render package calls.
- Added preview page navigation in the TUI for multi-page rendered letters.
- Added explicit plain-text/Markdown-source input-format rules and safe
  unsupported-format fallback.
- Added golden render fixtures for text layout, terminal preview output, and
  PDF artifact metadata.
- Added small-terminal preview line budgeting.
- Added `migrations/0003_rendered_artifacts.sql` and verified it against the
  local Docker Postgres contract suite.

Slice 4: pricing, payment, and review foundation.

- Added pricing primitives that quote from rendered page count.
- Added a payment provider boundary and deterministic fake payment provider.
- Added `CheckoutService` to create fake payment intents tied to rendered
  artifact hashes.
- Added an explicit TUI review step: preview shows price, first `ctrl+s` moves
  to review, second `ctrl+s` creates the fake payment intent.
- Added durable payment intent domain/storage primitives with in-memory and
  Postgres implementations.
- Added `migrations/0004_payment_intents.sql` and verified it against the local
  Docker Postgres contract suite.
- Changed live SSH sessions to use persistent checkout: identified users now
  save a letter, store the rendered PDF artifact, and record a payment intent
  under an idempotency key.
- Added durable payment event storage and `migrations/0005_payment_events.sql`.
- Added `PaymentWebhookService` to ingest provider events idempotently, update
  payment intent status, and advance paid letters to `payment_authorized`.
- Added Stripe-shaped webhook decoding and HMAC signature verification boundary
  with deterministic signed-payload tests.
- Added real Stripe test-mode provider implementations using the existing
  provider boundary and checkout idempotency keys. The runtime `stripe` provider
  now uses hosted Stripe Checkout sessions so terminal users can pay through a
  browser URL without entering card details in SSH.
- Added `internal/runtime` so SSH and API entrypoints share env parsing, store
  setup, migrations, and payment-provider selection.
- Added `cmd/snailmail-api` with `POST /webhooks/stripe` and `GET /healthz`.
  The Stripe endpoint preserves the raw request body for signature verification,
  ingests payment events idempotently, and returns small JSON responses.
- Added small Stripe Checkout success/cancel return pages in the API process.
- Added `requires_payment_method` and `processing` payment statuses so the
  domain can represent real Stripe PaymentIntent lifecycle states.
- Added durable checkout URL storage on payment intents so an idempotent retry
  can continue to show the same hosted payment link.
- Documented Terminal.shop-inspired UX direction, but kept the live TUI on the
  last stable wizard layout after the first app-shell spike proved too buggy.
- Added saved contact/address-book primitives: `domain.Contact`,
  `app.ContactService`, store methods, memory/Postgres implementations, and
  `migrations/0007_contacts.sql`.

## Next Slice

Continue Slice 4/UX hardening: payment completion and durable account surfaces.

- Improve the TUI payment-completion state after hosted Checkout creation:
  clearer copy, a "waiting for payment" refresh/poll loop, and a clean resume
  path if the SSH session disconnects.
- Re-approach Terminal.shop-style UI as a designed slice with screenshots and
  regression tests before making it the default shell.
- Wire saved-contact selection into compose once the UI direction is stable.
- Add order/mail history listing from persisted letters and mail events.
- Add idempotency keys for eventual final send submission.
- Keep using persisted artifact IDs and hashes as the payment/fulfillment
  boundary.
- Keep Postgres `BYTEA` artifact storage for local/invite beta; revisit
  encrypted object storage before public paid scale.
- Add invite creation from the TUI and deliver those invites through the mail
  flow once fulfillment exists.
- Add account recovery/re-linking for revoked or rotated SSH keys.
- Add visible recovery for autosave failures.
- Keep the TUI calling app services; do not let it talk directly to storage.
