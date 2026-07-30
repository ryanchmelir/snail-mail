# Snail Mail Project Context

This document stores the current product decisions and operating assumptions so
future work can resume without reconstructing the whole conversation.

## Current Product Shape

- Working concept: an SSH TUI for sending real personal letters through
  USPS-compatible fulfillment.
- Working positioning: "Real mail, sent like code."
- Product/domain naming: `stamps.sh` is the settled product name.
- Initial audience: developers attracted by novelty, taste, and terminal-native
  workflows; personal mail is the first real use case.
- Business posture: novelty-first microbusiness. Optimize for delight,
  shareability, one-off sends, low operating cost, and sober safety around
  payment/private content/real mail. Do not build toward professional mail,
  CRM, marketing, sales, accounting, bulk-send, or WYSIWYG workflows unless
  post-launch demand clearly pulls the product there.
- Launch style: public launch only when the irreversible path is trusted.
  Do not build invite-only, whitelist, or mailed-invite mechanics as product
  strategy. Optional access codes may remain as local/operator controls, not as
  growth or MVP requirements.
- Payment default: Stripe.
- Mail provider default: Lob, unless evaluation reveals a better fit.

## Principal Defaults

- Keep Go, Wish, Bubble Tea, and Lip Gloss for the flagship SSH experience.
- Build a modular monolith first: one codebase, clear internal boundaries,
  multiple entrypoints as needed.
- Keep business truth outside the TUI. The TUI should call application services;
  payment, rendering, fulfillment, persistence, and lifecycle state should live
  behind tested domain boundaries.
- Production Lob letters use a deterministic app-generated PDF from
  `internal/render`, not a hand-authored Lob Dashboard template. The PDF body
  contains only user letter content; Lob owns the envelope-window recipient
  address from the Letter API `to` fields, and fulfillment sends the approved
  sender/return address through the Letter API `from` fields.
- Browser and Stripe-facing brand icon assets live in `internal/web/assets`.
  Public pages and checkout return pages should advertise the same favicon,
  Apple touch icon, manifest icons, and Stripe square upload asset.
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
- It supports small, low-volume launch economics without overbuilding.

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

## Production Fulfillment Invariant

If a customer can pay for a letter, the paid order must already contain the
immutable fulfillment inputs required to queue and submit it: rendered
mailpiece artifact, approved recipient validation, and approved sender/return
snapshot plus return validation. Do not let payment succeed with a hidden
post-payment validation blocker. Historical repair paths may exist for legacy
orders, but they must be one-order, dry-run-first, support-confirmed,
redacted, and implemented through app/store commands rather than direct
database edits.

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
- Added durable invite/access-code records. `SNAILMAIL_INVITE_CODES` are
  bootstrapped into storage as one-time access codes.
- Added optional access-code gating: when `SNAILMAIL_REQUIRE_INVITE=true`,
  unknown SSH keys must use an unclaimed code as the SSH username. The first
  successful session claims the code; known keys can reconnect without it. This
  remains a local/operator access-control tool, not the public launch model.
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
- Added an explicit TUI review step for price/payment confirmation. Current TUI
  keymap uses `tab review` from the letter body and `enter payment` from Review;
  `ctrl+s` is save-only.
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
- Added Stripe provider-reference reconciliation so hosted Checkout Session IDs
  and later PaymentIntent IDs both resolve to the same durable local payment
  intent. This keeps `checkout.session.completed` and `payment_intent.*`
  webhooks idempotent against the same letter.
- Added a small payment-status read model for the TUI/payment-wait flow:
  waiting, processing, paid, failed, and canceled.
- Changed local runtime env loading to read `.env.local` before `.env`, and
  removed `.env.local` from version control while leaving the local file in
  place.
- Added a second TUI app-shell pass inspired by Terminal.shop: a `stamps.sh`
  launch splash, persistent top nav, write/account/checkout tabs, breadcrumbs,
  stable footer shortcuts, direct tab shortcuts, two-panel layouts, compact
  preview/review/checkout panels, hard-wrapped Checkout URLs, and tests for
  shortcut capture, account-tab return behavior, splash lifecycle, stable shell
  height, tab navigation, checkout shortcut behavior, and URL wrapping.
- Added UI affordances for contact email, return-address summary, account mail
  history, saved recipients, and pre-payment validation. These are intentionally
  documented as backend gaps below until the application layer supports them.

Slice 5: payment completion and UI truth.

- Added per-user payment intent listing to `storage.Store`, memory storage,
  Postgres storage, and storage contract tests.
- Extended `app.PaymentStatusService` so it can list a user's payment history
  and find the latest open hosted Checkout for reconnect/resume flows.
- Wired the live SSH process to pass `ContactService` and
  `PaymentStatusService` into the TUI.
- Wired the TUI checkout screen to refresh payment status, poll while a payment
  is waiting/processing, expose a manual `r` refresh shortcut, and replace
  "send is stubbed" with payment-state-specific copy.
- Wired known users opening checkout without a complete active draft to resume
  the latest open hosted Checkout.
- Wired the account tab to show basic payment history and saved-recipient
  summaries from app services.
- Hardened Stripe webhook handling after live local checkout testing:
  unsupported but signed Stripe events such as `customer.created` and
  `charge.succeeded` now return a 200 ignored response instead of polluting
  Stripe CLI/dashboard logs. The parser now gates on event type before mapping
  statuses so charge objects cannot masquerade as PaymentIntent webhooks.
- Added `docs/web-checkout-bridge-architecture.md` to define the first-party
  short checkout URL, web/API route shape, token policy, TUI contract, and
  future website growth path. The key decision: Stripe's raw Checkout URL is a
  transport detail; the TUI should present `https://stamps.sh/pay/{token}`.
- Added `docs/lob-fulfillment-slice-plan.md` for the next backend slice:
  fulfillment domain/storage, fake provider, Lob adapter, webhooks, worker,
  idempotency, and live-send safety.
- Added `docs/agent-welcome-and-role-handoff.md` to split the next work across
  a Web Checkout Bridge Engineer and a Fulfillment Platform Engineer.
- Added `docs/address-deliverability-slice-plan.md` and expanded
  `docs/agent-welcome-and-role-handoff.md` for the Address & Deliverability
  Engineer role: fake validation provider, Lob Address Verification adapter,
  durable validation snapshots, and pre-payment/pre-fulfillment gating.
- Added `docs/integration-review-2026-05-29.md` after reviewing the first
  combined developer delivery. The review accepts the work as a development
  milestone, records P1/P2 hardening items, and requires separate workstream
  branches going forward.
- Added `docs/worktree-operating-model.md` after the first parallel-agent
  collision. Future Web Checkout, Fulfillment, and TUI/UX work should happen
  in separate physical Git worktrees, with this repository path kept as the
  principal/integration worktree.
- Kept retry and fulfillment copy honest: failed/canceled retry is not wired,
  and paid letters are ready for the mailing queue, but Lob fulfillment remains
  the next backend slice.

Slice 6: fulfillment foundation.

- Added `domain.FulfillmentSubmission` and `domain.FulfillmentEvent` for
  provider submission attempts and idempotent fulfillment lifecycle events.
- Extended the shared storage boundary, memory store, Postgres store, reusable
  storage contract tests, and `migrations/0009_fulfillment.sql` for durable
  fulfillment submissions/events.
- Added `app.FulfillmentService` to queue paid letters, submit queued
  submissions, ingest provider events, expose a fulfillment status view, and
  advance letters through `queued`, `submitted_to_provider`,
  `accepted_by_provider`, `mailed`, `failed`, and `cancelled`.
- Added a deterministic fake fulfillment provider so tests and local
  development can exercise the same service/storage path without sending mail.
- Added a Lob fulfillment adapter that sends the persisted rendered PDF
  artifact through a provider boundary with Basic Auth, `Idempotency-Key`,
  configured return-address data, and an explicit live-send guard.
- Added Lob webhook signature verification and `POST /webhooks/lob`, including
  duplicate event handling, invalid signature rejection, and signed unsupported
  event ignores.
- Added `cmd/snailmail-worker` to submit pending fulfillment submissions when
  `SNAILMAIL_FULFILLMENT_ENABLED=true`.
- Added nonterminal `submission_unknown` for ambiguous provider submission
  errors so paid letters stay queued instead of being marked terminally failed.
- Added Lob submit-config validation for API key and live-send guard before
  worker submission mutates paid letters. Return-address validation happens
  through the app address-validation gate before provider submission.
- Added a checkout-link secret guard so production-like environments cannot use
  the local development fallback secret.
- Added `migrations/0011_fulfillment_unknown_active_index.sql` to preserve the
  active-submission uniqueness rule for dev databases that already applied the
  original fulfillment migration before `submission_unknown` existed.

Slice 7A: fulfillment worker operations.

- Added attempt count, last/next attempt timestamps, lease owner, and lease
  expiry fields to fulfillment submissions with
  `migrations/0013_fulfillment_worker_ops.sql`.
- Added storage-backed fulfillment claiming so workers atomically lease due
  pending submissions before provider submission. Memory uses its process lock;
  Postgres uses `FOR UPDATE SKIP LOCKED`.
- Added worker-level provider submit-config validation before claims, so local
  Lob config errors and live-send guard failures do not lease rows or schedule
  retries.
- Added retry scheduling for still-pending recoverable worker/preflight errors
  with shared exponential backoff configuration.
- Defined `attempt_count` as claimed worker submission attempts. Retry
  scheduling and provider webhooks do not increment it separately.
- Defined `submission_unknown` as provider-reconciliation-first. The worker
  does not automatically retry unknown outcomes because the provider request may
  have succeeded even if our process did not observe the result.
- Added `FulfillmentService.RecoverUnknownSubmission` as the first app-layer
  boundary for post-reconciliation retry release or manual failure.
- Added `cmd/snailmail-admin fulfillment unknown` to list unknown submissions,
  release a reconciled unknown back to `pending`, or mark it failed. Retry
  release requires `--confirm-no-provider-mail`.
- Added `FulfillmentService.InspectProviderSubmission` and
  `cmd/snailmail-admin fulfillment submissions inspect-provider` for read-only
  provider state checks before recovery. Lob inspection can retrieve by
  provider submission id or list by fulfillment metadata.
- Added `cmd/snailmail-admin fulfillment submissions list/detail` so operators
  can see unknown, pending, and failed rows with attempts, next retry, lease,
  failure, idempotency, and recovery notes.
- Added `FulfillmentWorkerObserver` and structured worker outcome logging for
  claimed, submitted, retry, unknown, failed, skipped, lease conflict, and
  submit error counts.
- Added nonterminal `retry_exhausted` so max retry attempts escalate to
  operator review instead of terminally failing or retrying forever. The row
  stays active for per-letter uniqueness and can be released with
  `cmd/snailmail-admin fulfillment submissions release-retry` after operator
  review.
- Added worker alert codes for `fulfillment_retry_exhausted`,
  `fulfillment_submission_unknown`, repeated submit errors, lease conflicts,
  and worker fatal errors.
- Added `FulfillmentAlertSink` and structured alert records so alerts can be
  delivered to logs now and later routed to Slack, PagerDuty, or email without
  moving provider logic into commands or the TUI.
- Added a minimal routed HTTPS webhook implementation behind
  `FulfillmentAlertSink`. `SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook` preserves
  structured log delivery and also posts redacted alert JSON to
  `SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL`.
- Added opt-in `cmd/snailmail-worker` loop mode with configurable interval,
  jitter, worker-error backoff, graceful signal shutdown, and loop-level
  alerting when submit errors repeat across consecutive runs.
- Added `cmd/snailmail-admin fulfillment lob verify-test-submit` and
  `app.VerifyLobTestSubmission` for an operator-safe Lob test-mode submission
  smoke path. It requires explicit confirmation, requires `LOB_API_KEY` to
  begin with `test_`, forces live sends off, uses synthetic PDF content, and
  validates Lob's response id plus raw status against an explicit allowlist.
- Ran the Lob test-mode verification path against the real Lob test API on
  2026-05-30 with operator test credentials. The redacted result returned
  `raw_status=processed`, mapped to local status `submitted`, with live sends
  disabled.
- Added `docs/fulfillment-live-send-readiness-checklist.md` as the controlled
  live-send gate. Live Lob sends remain blocked until address
  validation/correction is wired into payment and fulfillment, routed alerting
  exists or receives an explicit exception, a one-shot pilot is scoped, and
  principal/product approval is recorded.
- Added `docs/fulfillment-live-send-preflight-runbook-2026-05-30.md` for the
  exact-command preflight. The runbook requires the final merge/integration
  owner to set the target release commit from the actual approval commit, then
  covers commit verification, Lob test-mode submit verification, an isolated
  fake-provider one-shot worker startup, target admin list/detail/provider
  inspection checks, and stop/rollback procedure while keeping
  `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`.
- Added `docs/fulfillment-alert-routing-decision.md` to frame the pending
  choice between implementing a real `FulfillmentAlertSink` delivery target and
  approving a written log-only pilot exception. Without one of those decisions,
  alert routing remains a live-send blocker.
  The webhook sink is now implemented, so the remaining decision is target
  webhook verification versus an explicit log-only pilot exception.
- Ran the first Fly staging fulfillment alert-routing check on 2026-05-30 and
  recorded it in
  `docs/fulfillment-staging-alert-routing-smoke-2026-05-30.md`. Fulfillment,
  live sends, and worker loop were all confirmed disabled; no fulfillment
  submissions matched; alert delivery was not verified because the staging app
  does not yet have `SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook` or webhook target
  env configured.
- Platform resolved the staging alert target by routing webhook alerts to the
  integrated staging API path
  `/internal/fulfillment-alerts/staging-sink`, guarded by a Fly secret bearer
  token. Fulfillment reran the staging-safe smoke with fulfillment disabled,
  live sends disabled, and worker loop disabled; routed staging alert delivery
  is now smoke-verified. Exact-release preflight and principal/product approval
  still block live sends.
- Changed `cmd/snailmail-worker` to use the app worker orchestration instead of
  directly listing and submitting pending rows.

Slice 7B: checkout orchestration.

- Added `app.CheckoutCoordinator` for the persistent Stripe checkout path. It
  reserves the local payment intent, creates the first-party checkout link, and
  only then creates the Stripe Checkout Session.
- Stripe Checkout Sessions now receive token-specific first-party
  `/pay/{token}/success` and `/pay/{token}/cancel` return URLs when created
  through the coordinator.
- Added storage updates that let a locally reserved payment intent and
  checkout link be filled with provider Checkout Session, PaymentIntent,
  checkout URL, and expiry data after Stripe responds.
- Added `migrations/0012_checkout_links_provider_session_partial_index.sql` so
  pre-provider checkout links can temporarily have an empty provider Session ID
  without colliding with each other.
- Kept raw Stripe Checkout URLs as stored server-side redirect/recovery data
  and presentation fallback only; the TUI-facing read model continues to prefer
  `short_checkout_url`.
- Kept the web surface intentionally small: checkout bridge redirects,
  token-specific success/cancel pages, and webhook/API functionality.
- Added app-layer payment retry semantics without a new migration: each retry
  creates a distinct `payment_intents` attempt row for the same stored
  letter/artifact, with a fresh checkout link and provider Session.
- Retry is available for failed, canceled, and checkout-link-expired attempts.
  Repeating a retry against the same previous attempt is idempotent; if the
  retry attempt later fails, retry the newer attempt.
- Payment status now treats expired checkout links as retryable instead of
  refreshable.
- Wired terminal-facing retry controls to `CheckoutService.RetryPaymentIntentForUser`.
  From the checkout screen, `p` creates a fresh first-party checkout link for a
  failed, canceled, or expired attempt while preserving the same letter/artifact
  boundary.

Slice 7C: checkout attempt read-model foundation.

- Added an app-layer checkout attempt history over existing payment intent rows,
  grouped by the same letter/artifact. This keeps retry history readable without
  adding another migration during the current integration window.
- Added explicit attempt states for open, processing, paid, failed, canceled,
  expired, and superseded.
- Made paid attempts win for the letter/artifact group, and made newer unpaid
  attempts supersede older unpaid attempts.
- Changed `/pay/{token}`, `/pay/{token}/success`, and `/pay/{token}/cancel` to
  consult the app attempt read model before redirecting or rendering a return
  page. Canceled, failed, expired, superseded, processing, and paid states now
  converge with webhook-updated payment state.
- Kept the bridge small: no account pages, receipt pages, or marketing site in
  the checkout branch.

Slice 7D: order/payment-attempt design.

- Added `docs/order-payment-attempt-schema-design.md` as a design-only proposal
  for splitting the current payment-row retry model into a durable
  `MailOrder` plus `PaymentAttempt` boundary.
- Proposed that orders own the letter/artifact/price/final payment outcome,
  while attempts own one provider checkout session and one checkout link.
- Documented the intended service changes for checkout orchestration, retry,
  token resolution, Stripe webhooks, payment status reads, and fulfillment
  queueing.
- Deferred migrations and runtime implementation until the model is aligned.

Slice 7E: order/payment-attempt schema foundation.

- Added `migrations/0015_mail_orders_payment_attempts.sql` with new
  `mail_orders` and `payment_attempts` tables.
- Added `domain.MailOrder` and `domain.PaymentAttempt` with validation for the
  accepted naming and status model.
- Added memory/Postgres storage methods plus shared store contract coverage for
  order idempotency, attempt provider references, active/paid uniqueness,
  superseded audit fields, and order payment rollup.
- Kept checkout, webhook, TUI, and fulfillment runtime paths on legacy
  `payment_intents`; no behavior has flipped to the new tables yet.

Slice 7F: order/payment-attempt dual-write foundation.

- Checkout creation now dual-writes a `MailOrder` plus `PaymentAttempt` beside
  the legacy `payment_intents` row. In the Stripe coordinator path, the attempt
  exists before provider Session creation and is filled with provider
  references after Stripe responds.
- Retry continues through `CheckoutService.RetryPaymentIntentForUser` and now
  creates the next payment attempt under the same mail order while marking the
  previous unpaid attempt `superseded`.
- Stripe webhook ingestion still records legacy payment events and updates
  legacy payment intents first, then syncs provider references and paid,
  processing, failed, canceled, or expired state to the matching payment
  attempt and order rollup.
- TUI/API payment reads, `/pay/{token}` lookup, checkout links, payment events,
  and fulfillment still use legacy `payment_intents`; no read model has flipped
  to the new order/attempt tables yet.

Slice 7G: historical order/payment-attempt backfill and audit.

- Added `OrderAttemptBackfillService` to scan legacy `payment_intents`, group
  them by user/letter/rendered artifact, and report the order/attempt records
  that would be created or repaired.
- Added `snailmail-admin payments order-attempts backfill`, defaulting to
  dry-run/report mode. `--apply` is required before writing missing
  `MailOrder` and `PaymentAttempt` records.
- Backfill preserves one order per letter/artifact snapshot and one attempt per
  legacy payment row. Older unpaid attempts become explicit `superseded`
  attempts pointing at the paid attempt when present, otherwise the latest
  attempt.
- Added consistency checks for ambiguous paid rows, snapshot mismatches,
  existing attempt/order mismatches, provider-reference drift, and order rollup.
- TUI/API payment reads, `/pay/{token}` lookup, checkout links, payment events,
  and fulfillment remain legacy-backed after backfill; the read-model flip is
  still a separate slice.

Slice A1: address validation foundation.

- Added `internal/address` with a provider-independent address-validation
  interface, request/result types, and deterministic fake provider scenarios
  for deliverable, corrected, undeliverable, provider-error, and unknown-status
  outcomes.
- Added `domain.AddressValidation` snapshots that preserve both the
  user-entered address and provider-normalized result, plus purpose, status,
  correction reason, approval metadata, provider reference, raw provider
  status, and confidence score.
- Extended the shared storage boundary with durable address-validation snapshot
  create/get/list/approve methods, memory/Postgres implementations,
  `migrations/0016_address_validations.sql`, and shared store contract tests.
- Added `app.AddressValidationService` so TUI, checkout, and fulfillment code
  can consume local app/domain results instead of provider response shapes.
  Provider errors and unknown provider statuses become
  `provider_unavailable`, never `deliverable`.
- Added runtime config shape for
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake|lob`. `fake` is wired now;
  `lob` intentionally errors until Slice A2 implements the adapter.

Slice A2: Lob address verification adapter.

- Added a Lob US Address Verification adapter behind `internal/address`, using
  `POST /v1/us_verifications` with Basic Auth and provider-independent result
  mapping.
- Wired `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob` through runtime config.
  `LOB_API_KEY` is required and `LOB_API_BASE_URL` can point tests at a local
  fake HTTP server.
- Mapped Lob `deliverability` values into local address validation statuses:
  deliverable, unit-correction cases, undeliverable, and fail-closed
  `provider_unavailable` for unknown statuses.
- Added local HTTP tests for request shape, auth, response mapping,
  single-line fallback, non-US fail-closed handling, and redacted API errors.
- Documented that Lob test mode validates request shape and documented dummy
  responses only; it is not proof of real-world address deliverability.

Slice A3: address validation product gates.

- Added an app-layer address-validation gate read model with fail-closed
  reasons for missing, stale, unapproved, undeliverable, and
  provider-unavailable snapshots.
- Checkout service paths, including the coordinated first-party checkout-link
  path, now refuse provider payment creation unless the current recipient
  address has an approved matching validation snapshot.
- Fulfillment queueing refuses unresolved recipient addresses, and provider
  submission rechecks recipient validation plus the return address before
  provider submission or letter state mutation.
- Recipient validation snapshot IDs are persisted on letters and copied into
  mail orders for auditability across payment and fulfillment.
- Gate errors intentionally contain only purpose, reason, status, and
  validation ID; the full entered/normalized addresses stay in app read models
  for downstream correction UI.

Slice A4: TUI validation review and approval.

- Added a TUI-facing `AddressValidationReview` read model with local states and
  actions for validate, approve, edit, and ready-to-mail decisions.
- Tightened approval to require the approving `user_id` at the app-service
  boundary; cross-user snapshot approval returns not-found and does not reveal
  another user's validation.
- Wired the SSH TUI preview to validate the current recipient address, display
  normalized correction suggestions, approve deliverable/corrected snapshots,
  and hide payment review until the current recipient input has an approved
  matching snapshot.
- Editing the recipient name/address or applying a saved recipient clears the
  local approval state so stale snapshots cannot be reused through the UI.
- Runtime TUI validation consumes `app.AddressValidationService`; it still does
  not call providers or parse Lob response shapes.
- Lob Address Verification is billable usage. The product contract is explicit
  validation only: preview entry, preview rendering, draft autosave, reconnect,
  account pages, and polling must reuse existing snapshots and must not spend a
  real provider request. Real validation is triggered by an intentional
  user/operator action such as `v validate address`.

Slice A5: address correction canonicalization.

- Accepted the principal direction that approved provider-normalized
  corrections become the canonical mailed/rendered address, not just support
  metadata confirming the originally typed address.
- Added `docs/address-correction-canonicalization-design.md` to define the
  invariant that the approved canonical address equals the preview address,
  rendered artifact address, pricing input, payment audit address, and
  fulfillment recipient address.
- Documented the required flow: explicit validation, user approval of the
  normalized candidate or edit/revalidate, local draft canonicalization before
  payment preview, stale artifact/payment fail-closed behavior, fulfillment
  against the same canonical address, and durable preservation of entered and
  normalized forms.
- Implemented the canonical boundary: approved recipient validations derive
  canonical name/address fields, TUI approval applies those values to the draft
  before payment review, checkout gates require canonical render input, and
  fulfillment rechecks exact recipient validation IDs plus rendered artifact
  agreement before provider submission.

Slice A6: return-address/account validation UX.

- Added a first-class account return-address model with one active return
  address per user, durable memory/Postgres storage, shared store contract
  coverage, and `migrations/0018_return_addresses.sql`.
- Added `app.ReturnAddressService` so account/TUI flows can save, review,
  explicitly validate, and approve return addresses through the existing
  address-validation app boundary.
- Preserved the recipient canonicalization invariant for return addresses:
  approval applies the provider-normalized canonical name/address back to the
  account row while the validation snapshot keeps entered and normalized forms
  for support/audit.
- Wired Account settings in the SSH TUI to edit the return address, save it
  without provider calls, validate only through explicit `ctrl+v`, and approve
  through explicit `ctrl+y`.
- Fulfillment now prefers the user's account return address over static
  provider config, exact-checks the stored return validation ID when present,
  and passes the canonical return address into provider submission requests.

Slice A7: address validation cost and usage observability.

- Added aggregate validation usage buckets over durable validation snapshots so
  one explicit address check is counted as one request without reading or
  printing full address lines.
- Added `app.AddressValidationUsageService` and
  `snailmail-admin address validations usage` with provider, purpose, and time
  filters plus operator-supplied Lob unit-cost estimates.
- The reporting path is read-only and does not instantiate or call an address
  validation provider; autosave, reconnect, account display, preview,
  fulfillment, and polling remain snapshot-only/passive.
- Documented the operator runbook in
  `docs/address-validation-usage-observability.md`, including that Lob test
  mode verifies request shape rather than real deliverability.

Slice A8: saved-recipient validation reuse.

- Added recipient-validation metadata to saved contacts: approved validation
  ID, checked timestamp, and a hashed fingerprint for the canonical saved
  name/address.
- `app.ContactService` can attach an already-approved matching recipient
  validation to a saved contact and clears metadata on normal saved-recipient
  edits.
- Applying a checked saved recipient hydrates the existing
  `AddressValidationService` review model from the durable snapshot, so checkout
  can reuse the approval without a provider call.
- The SSH saved-recipient picker and Account address-book detail surfaces now
  label saved recipients as `checked` or `not checked yet` from stored
  metadata.
- No autocomplete or passive/background Lob validation was introduced.

Slice A9: validation cost launch posture.

- Added `docs/address-validation-cost-launch-posture.md` to record the Lob AV
  unit-cost source/date for pilot estimates: Lob's public AV pricing page,
  accessed May 30, 2026, using the Developer monthly US verification overage
  rate of `$0.050` per additional request.
- Updated the operator usage command example to pass
  `--lob-unit-cost-cents 5`.
- Defined pilot warning/hard-stop thresholds for too many Lob address checks:
  warn over 25/day, hard stop over 50/day, hard stop over 100 total pilot
  checks, or hard stop over 3 checks per intended pilot mailpiece after
  excluding one-time return-address setup.
- Checked `SNAILMAIL_TEST_DATABASE_URL` again on May 30, 2026; it was still not
  present, so the real Postgres store contract remains pending rather than
  failed.
- Autocomplete remains explicitly out of scope.

Slice A10: address validation cost/reuse launch readiness audit.

- Added `docs/address-validation-cost-reuse-readiness-audit-2026-05-30.md`
  against `main` at `108cf05`.
- The audit confirms saved-recipient validation reuse, return-address
  validation posture, explicit provider-spending paths, non-spending reuse/read
  paths, cache/staleness rules, and the staged/production switch checklist for
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob`.
- The audit found no provider-call path that would spend Lob AV requests from
  autosave, reconnect, passive preview, account rendering, checkout,
  fulfillment, polling, saved-recipient reuse, or usage reporting.
- The remaining standalone verification follow-up is still the real Postgres
  store contract with `SNAILMAIL_TEST_DATABASE_URL`.

Slice A11: target-environment Lob validation switch runbook.

- Added `docs/lob-address-validation-switch-runbook-2026-05-30.md` as the
  operator checklist for switching a target environment from
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake` to `lob`.
- The runbook records exact environment/secret names only, requires a real
  Postgres store contract with `SNAILMAIL_TEST_DATABASE_URL`, and uses the
  read-only address-validation usage report with the launch
  `--lob-unit-cost-cents 5` estimate.
- It defines rollback to `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake` and
  manual QA for saved-recipient checked reuse plus explicit return-address
  validation.
- No provider behavior changed; autocomplete remains out of scope, and
  fulfillment live-send gates remain disabled until the separate fulfillment
  approval path completes.

Slice A12: target-environment Lob validation evidence preparation.

- Added `docs/lob-address-validation-target-evidence-2026-05-31.md` to define
  the evidence packet needed before a future target-environment switch from
  `fake` to `lob`.
- The record keeps the switch runbook as the source of truth for cost
  thresholds, rollback to `fake`, and saved-recipient/return-address manual QA.
- It documents that the real Postgres store contract is destructive and must
  run only against an approved scratch/restored/non-production
  `SNAILMAIL_TEST_DATABASE_URL`, from the exact reviewed commit with a Go
  toolchain.
- Local verification still skips because `SNAILMAIL_TEST_DATABASE_URL` is not
  set; no provider switch, autocomplete work, or fulfillment gate relaxation was
  performed.

Slice A13: staging Lob address validation test-mode posture.

- Added `docs/lob-address-validation-staging-test-posture-2026-05-31.md` as
  the Address handoff for Platform's staging-only switch from fake address
  validation to Lob test-mode address validation.
- The posture requires runtime evidence that staging uses
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob`, `LOB_API_KEY_MODE=test`, an
  unset `LOB_API_BASE_URL`, Postgres storage, fake fulfillment, and disabled
  fulfillment live-send guards before manual QA begins.
- Manual QA records usage deltas for explicit recipient and return-address
  checks, then proves saved-recipient reuse, return-address reuse, passive
  navigation, reconnect, checkout, and fulfillment checks do not create
  unnecessary repeat provider calls.
- Lob test mode is documented as provider-visible request/status-mapping
  evidence only; it does not prove real deliverability, arbitrary USPS/CASS
  correction, production credentials, live fulfillment, or autocomplete.
- No staging/production config was changed by Address, and no provider
  behavior, autocomplete path, or fulfillment gate was changed.

Slice A14: staging Lob address validation QA.

- Added `docs/lob-address-validation-staging-qa-2026-05-31.md` after Platform
  switched staging to `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob` with
  `LOB_API_KEY_MODE=test` and `LOB_API_BASE_URL=unset`.
- Runtime guardrails passed: staging API reported Postgres storage, Lob
  address validation, fake fulfillment, fulfillment disabled, worker loop
  disabled, and live sends disabled.
- The baseline usage report had two prior Lob recipient snapshots; the QA run
  measured deltas from that baseline.
- Explicit recipient validation created exactly one new approved Lob recipient
  snapshot; attaching it to a saved recipient allowed reuse without another
  Lob call, and editing the saved recipient cleared validation metadata without
  calling Lob.
- Explicit return-address validation created exactly one new approved Lob
  return snapshot; reopening/reviewing Account return-address state created no
  additional Lob call.
- Passive TUI-facing read/gate paths for saved recipient review, return
  address review, preview, and checkout gate/read-model checks created no
  additional Lob calls.
- The QA used a temporary staging helper binary that called the same app
  services the TUI consumes, printed only redacted status/count evidence, and
  was removed after the run.
- Lob test mode remains provider-visible integration evidence only; it does not
  prove real deliverability for arbitrary addresses, production Lob
  credentials/billing, live fulfillment, or autocomplete.

Slice A15: provider-evidence decision model for minimal-keystroke validation.

- Added `docs/address-validation-provider-evidence-decision-model.md` as the
  app-contract design for deciding auto-continue, needs-user-choice,
  block-undeliverable, and block-provider-unavailable from provider evidence
  rather than raw string diffs.
- The model maps Lob `deliverability`, `components`,
  `deliverability_analysis`, DPV confirmation/footnotes, active/vacant/risk
  flags, and `lob_confidence_score` into provider-independent evidence and a
  `ValidationDecision`.
- Safe standardization requires evidence such as deliverable status, DPV `Y`,
  AA/BB-style footnotes, no missing/invalid secondary or primary signals, no
  inactive/vacant/EWS risk, and high/unknown confidence; material corrections
  and risks require user choice or fail closed.
- Proposed storage separates immutable entered/provider-normalized validation
  snapshots from selected mailing-address approval records so preview, render,
  payment audit, and fulfillment agree on the exact approved address.
- The test plan covers decision fixtures, storage parity, checkout/fulfillment
  gates, and repeated-tab/reuse paths so auto-validation does not create
  duplicate provider calls.
- No TUI implementation, provider behavior, autocomplete, or fulfillment gate
  relaxation was included in this slice.

Slice A16: provider-independent evidence classifier implementation.

- Added provider-independent evidence and decision types under
  `internal/address`, including decision outcomes for `auto_continue`,
  `needs_user_choice`, `block_undeliverable`, and
  `block_provider_unavailable`.
- Lob US Verification responses now map `deliverability`, `valid_address`,
  `components`, `deliverability_analysis` DPV signals, and
  `lob_confidence_score` into that evidence model before deriving legacy
  snapshot status/correction fields.
- The classifier auto-continues only with provider-backed safe standardization
  evidence such as DPV `Y`, AA/BB footnotes, active/not-vacant signals, and
  high/unknown confidence; material unit/risk signals require user choice.
- Undeliverable evidence such as DPV `N`, missing/invalid primary, invalid box,
  and phantom route signals blocks mail. Unknown deliverability, unknown DPV
  confirmation/footnotes, invalid confidence levels, contradictory
  `valid_address=false`, and provider/API errors fail closed as provider
  unavailable.
- Added focused tests for DPV `Y/D/S/N`, missing/invalid units,
  inactive/vacant/EWS risk flags, confidence, unknown Lob statuses, and
  unknown evidence. No TUI behavior, checkout gate relaxation, fulfillment gate
  relaxation, autocomplete, or provider switch was included.

Slice A17: durable minimal-keystroke address decision contract.

- Added durable `address_validation_approvals` storage so immutable validation
  evidence/snapshots stay separate from the selected mailing name/address the
  app is allowed to use for preview, payment audit, and fulfillment.
- Address validation snapshots now persist provider-independent evidence
  version/hash, redacted evidence JSON, decision outcome, correction class, and
  stable reason codes.
- `AddressValidationService` now exposes recipient/return continue paths that
  reuse existing approvals or current-input snapshots before making an explicit
  provider call, and collapses concurrent same-input checks into one provider
  request.
- Saved recipients and account return addresses now point at approval evidence
  and selected-address fingerprints, so reuse is honest and edits clear stale
  validation metadata. Existing checked metadata from the pre-approval-record
  shape can be upgraded to approval-backed reuse without calling the provider
  when the saved address still matches the approved canonical address.
- Checkout and fulfillment gates now require approval-backed selected-address
  matches and continue to reject missing, stale, undeliverable,
  provider-unavailable, and selected-address mismatch states.
- Tests cover memory/Postgres approval parity, unapproved approval rejection,
  repeated-tab/in-flight reuse, saved-recipient reuse, return-address reuse,
  provider-unavailable gates, and selected-address mismatch without repeat
  provider calls. No TUI behavior, autocomplete, provider switch, live sends, or
  fulfillment gate relaxation was included.

Slice A18: Lob US Verification test-mode contract correction.

- Re-read Lob's official US Verifications Test Env docs on 2026-06-01 and
  documented the provider contract in
  `docs/lob-us-verification-test-mode-contract.md`.
- Documented Lob fixture inputs now send the fixture value through
  `primary_line` with a five-digit `zip_code` and omit normal city/state
  components for the fixture request shape. Single-line fixture entries also
  use `primary_line` plus `zip_code=11111`.
- Added exact outgoing request-body tests for `deliverable`, `missing unit`,
  `incorrect unit`, `undeliverable block match`, and one arbitrary
  real-looking address.
- Arbitrary real-looking addresses under a Lob `test_...` key remain
  `provider_unavailable` with reason `lob_test_fixture_required`; they are not
  represented as real undeliverability or deliverability proof.
- Live keys keep strict evidence classification and do not use the
  test-fixture decision shortcut.
- Added `snailmail-admin address validations lob-test-fixtures
  --confirm-lob-test-mode` so staging can produce redacted, durable
  provider-visible proof after Platform deploys the fix.
- Deployed the fix to Fly staging release `v22` and recorded
  `docs/lob-us-verification-test-mode-staging-proof-2026-06-01.md`: Lob test
  mode returned `deliverable` / `auto_continue` for the `deliverable` fixture,
  user-choice states for correction fixtures, `undeliverable` for the block
  fixture, and `provider_unavailable` with `lob_test_fixture_required` for an
  arbitrary real-looking address.

Slice A19: structured address contract.

- Added `domain.StructuredAddress` as the primary app/domain contract for
  USPS/Lob addresses: street 1, optional street 2, city, state, postal code,
  and country defaulting to `US`.
- Added `docs/address-structured-contract.md` to document the contract,
  persistence shape, validation boundary, approval/reuse semantics, and legacy
  compatibility posture.
- Contacts and account return addresses now persist structured fields alongside
  the existing line-oriented address JSON. Legacy line-only records remain
  readable and are not rewritten by the migration.
- `app.AddressValidationInput`, `ContactInput`, and `ReturnAddressInput` accept
  structured addresses. When valid structured fields are present, the app uses
  the shared renderer to derive the mailing lines used for preview, payment
  audit, approval fingerprints, checkout, and fulfillment.
- The Lob US Verification adapter sends structured input directly through
  `primary_line`, optional `secondary_line`, `city`, `state`, and `zip_code`.
  The old line parser remains only as a legacy/free-text fallback.
- Saved-recipient and return-address validation reuse still points at approval
  evidence and selected-address fingerprints, so repeated review/reuse avoids
  duplicate provider calls.

Slice A20: structured Lob validation production-readiness proof.

- Added `snailmail-admin address validations structured-lob-proof
  --confirm-lob-test-mode` to exercise one structured recipient validation and
  one structured return-address validation through app services and the
  configured Lob provider.
- The command records redacted provider mode, fixture flag, status/decision,
  usage deltas, and saved-recipient/sender-profile reuse snapshot deltas. It
  prints no names, address lines, provider bodies, secrets, or IDs beyond local
  validation/approval presence.
- Added `docs/structured-lob-validation-production-readiness-proof-2026-06-01.md`
  with the exact staging command, expected pass shape, local verification,
  staging proof output, baseline Lob usage count, and pending real Postgres
  contract route.
- After Platform deployed integrated commit `f706dc8` as Fly release v25,
  `structured-lob-proof` passed on staging with `storage=postgres`,
  `address_provider=lob`, `lob_api_key_mode=test`, and `lob_api_base_url=unset`.
- The proof created exactly two Lob validation snapshots: one structured
  recipient and one structured return address. Saved-recipient reuse and
  sender-profile review both reported `reuse_created_snapshots=0`.
- The real Postgres store contract remains blocked locally because no approved
  `SNAILMAIL_TEST_DATABASE_URL` is available.

Slice F-live-readiness-audit: recipient canonicalization review.

- Added `docs/fulfillment-live-send-readiness-audit-2026-05-30.md` against
  `main` at `41801ad` to record that recipient validation/correction
  canonicalization now satisfies the recipient side of live-send readiness.
- Updated the fulfillment live-send checklist again after Slice A6 so current
  readiness separates completed recipient and return-address validation work
  from remaining hard blockers: live sends stay disabled, routed alerting needs
  a real sink or explicit exception, exact-commit preflight is still required,
  validation cost observability was still open at that point, and
  principal/product approval has not been granted.

Slice 7H: operator checklist for order/payment-attempt backfill rollout.

- Added `docs/order-attempt-backfill-rollout.md` as the staging/operator runbook
  for `snailmail-admin payments order-attempts backfill --dry-run`.
- The checklist explains report fields, acceptable `--apply` gates,
  stop-the-line mismatch codes, post-apply verification, and rollback posture.
- The checklist explicitly keeps TUI/API reads, `/pay/{token}`, checkout links,
  payment events, and fulfillment on legacy `payment_intents` until a later
  read-model flip.

Slice 7I: staging-like order/payment-attempt backfill dry-run report.

- Ran the order/attempt backfill checklist against the local Postgres
  smoke-test database as staging-like data and preserved the report in
  `docs/order-attempt-backfill-dry-run-report-2026-05-30.md`.
- The limited and full dry-runs both scanned 5 legacy payment-intent groups,
  reported 4 orders/attempts to create, 1 existing order/attempt, and 0 issues.
- No `--apply` command was run, and no TUI/API/payment read model was flipped.

Slice 7J: real staging order/payment-attempt backfill dry-run blocker.

- Attempted to locate a real staging database target and staging
  backup/snapshot ID for the order/attempt backfill dry-run.
- Preserved the blocker report in
  `docs/order-attempt-backfill-staging-dry-run-blocked-2026-05-30.md`.
- The session had no staging database URL, no staging env file, no Fly apps, and
  no Supabase projects available; the only discovered snail-mail env pointed at
  local Postgres.
- No `--apply` command was run, and no TUI/API/payment read model was flipped.

Slice 7K: real Fly staging order/payment-attempt backfill dry-run report.

- Used the Fly staging target from
  `docs/fly-staging-provisioning-run-2026-05-30.md`: app
  `snailmail-staging`, org slug `stamps-sh`, backup ID
  `backup_1780169032_0613dc5345dbf5d0`, release
  `L4gbaJ933MmgDHgQjjLNJMv8l`, and deployed commit `9c21f4b`.
- Ran the limited and full order/attempt backfill dry-runs inside Fly through
  `flyctl ssh console -a snailmail-staging --process-group api`.
- Both dry-runs scanned 0 legacy payment intents, reported 0 groups, and
  produced 0 issues.
- Preserved the redacted report in
  `docs/order-attempt-backfill-fly-staging-dry-run-report-2026-05-30.md`.
- No `--apply` command was run, and no TUI/API/payment read model was flipped.

Slice 7L: staging Stripe checkout/webhook proof plan.

- Added `docs/staging-stripe-checkout-webhook-proof-plan.md` for the next Web
  Checkout staging milestone: Stripe test checkout works against Fly staging
  and webhooks update payment state reliably.
- Documented that current Fly staging cannot generate checkout end to end
  without another entrypoint. The deployed app has only the `api` process
  group; API routes receive/display checkout and webhook state, and
  `snailmail-admin` has no create-checkout command.
- Identified the exact missing entrypoint as a staging SSH/TUI process group
  and TCP service for `/app/snailmail-sshd`, with invite gating, Stripe test
  mode, migrations off for SSH, fulfillment disabled, and a host-key posture
  decision.
- The plan keeps `--apply`, payment read flips, `/pay` behavior changes,
  fulfillment, account pages, and marketing surfaces out of scope.

Slice 7M: staging Stripe checkout/webhook proof blocked on private SSH command.

- Verified Fly staging readiness after Platform enabled SSH/TUI: `api` and
  `sshd` process groups are started with checks passing, health returns `ok`,
  SSH TCP port `23234` is reachable, and required secret names including
  `SNAILMAIL_INVITE_CODES` are deployed.
- Preserved
  `docs/staging-stripe-checkout-webhook-proof-blocked-2026-05-30.md`.
- The owner-private `ssh -p 23234 invite-<code>@snailmail-staging.fly.dev`
  command was not available in this session, and the invite value was not read
  from Fly secrets or printed.
- No Stripe checkout was created, no `--apply` command was run, no payment read
  model was flipped, and `/pay` behavior was not changed.

Slice 7N: staging Stripe checkout/webhook proof rerun.

- Preserved
  `docs/staging-stripe-checkout-webhook-proof-rerun-2026-05-30.md`.
- Public SSH now reaches the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`; the TUI created a first-party
  `/pay/<redacted-token>` short checkout link.
- The first-party `/pay` link redirected to Stripe Checkout and a Stripe test
  card completed the Checkout Session. Stripe reported the session as
  `complete` and `paid`.
- The proof stopped before acceptance because the expected Stripe test-mode
  webhook endpoint `https://snailmail-staging.fly.dev/webhooks/stripe` was not
  configured in the Stripe account. App state therefore stayed
  `requires_action`/`open`, and no payment events were recorded.
- The order/attempt backfill dry-run scanned the one checkout row and reported
  zero issues, but paid-state behavior remains unaccepted until webhook delivery
  is configured and rerun.
- No `--apply` command was run, no payment read model was flipped, no `/pay`
  behavior was changed, and fulfillment/live sends stayed disabled.

Slice 7O: staging Stripe webhook endpoint configured.

- Preserved
  `docs/staging-stripe-webhook-endpoint-config-2026-05-30.md`.
- Created the Stripe test-mode webhook endpoint for
  `https://snailmail-staging.fly.dev/webhooks/stripe` with the README
  checkout/payment event set.
- Updated Fly staging `STRIPE_WEBHOOK_SECRET` from the endpoint signing secret
  without recording the secret value in repo docs, logs, or handoff.
- Verified the endpoint is enabled with `livemode=false`, staging API health is
  `ok`, the Stripe key mode is test, and fulfillment/live-send/worker-loop
  guardrails remain false.
- Web Checkout should rerun the SSH/TUI proof with a fresh checkout; the
  previous completed Checkout happened before the endpoint existed.

Slice 7P: staging Stripe checkout/webhook proof success.

- Preserved
  `docs/staging-stripe-checkout-webhook-proof-success-2026-05-30.md`.
- Reran the public SSH/TUI proof after Platform configured the Stripe
  test-mode webhook endpoint and updated Fly `STRIPE_WEBHOOK_SECRET`.
- The TUI created a fresh first-party `/pay/<redacted-token>` link; the link
  redirected to Stripe Checkout; Stripe test Checkout completed as paid; the
  first-party success return page showed `Payment Received`.
- The app recorded signed Stripe webhook events for
  `checkout.session.completed` and `payment_intent.succeeded`, the legacy
  payment intent converged to `succeeded`, and the dual-write payment attempt
  and order converged to `paid`.
- TUI refresh showed `Payment received` / `Payment: paid`, and reopening the
  first-party `/pay` token returned the paid page with `Cache-Control:
  no-store` instead of redirecting to Stripe.
- The order/attempt backfill dry-run scanned two payment rows, found existing
  order/attempt rows for both, and reported zero issues.
- No `--apply` command was run, no payment read model was flipped, no `/pay`
  behavior was changed, and fulfillment/live sends stayed disabled.

Slice 7Q: controlled payment read-model flip plan.

- Added `docs/payment-read-model-flip-plan-2026-05-30.md` as the design and
  rollout plan for moving payment reads from legacy `payment_intents` to
  `MailOrder` plus `PaymentAttempt`.
- Captured the accepted staging proof evidence: SSH/TUI created a first-party
  `/pay/<redacted-token>` link, Stripe test Checkout completed as paid,
  signed webhook events were recorded, legacy payment status converged to
  `succeeded`, order/attempt status converged to `paid`, TUI refreshed to paid,
  and `/pay` stopped redirecting after payment.
- Documented current legacy dependencies across `PaymentStatusService`, TUI
  refresh/reconnect/retry/history, `/pay` routes, checkout links, payment
  events, Stripe webhooks, admin backfill, and fulfillment.
- Defined the target order/attempt read model, affected surfaces, backfill and
  dry-run gates, stop-the-line mismatches, rollback posture, observability and
  support checks, and exact criteria for when runtime reads may flip.
- No runtime reads were flipped, no `/pay` behavior changed, no `--apply`
  command was run, and fulfillment/live sends stayed disabled.

Slice 7R: opt-in order/attempt payment status reader.

- Added `app.PaymentReadModel` with `legacy` and `order_attempt` modes.
  `PaymentStatusService` still defaults to legacy `payment_intents`, and the
  order/attempt reader is only selected through explicit service wiring or
  `SNAILMAIL_PAYMENT_READ_MODEL=order_attempt`.
- Wired the SSH/TUI and API entrypoints to parse the runtime setting while
  preserving `legacy` as the default.
- The order/attempt reader uses `MailOrder` and `PaymentAttempt` status,
  attempt pointers, provider refs, checkout links, and expiry behavior while
  preserving the current TUI/API compatibility shape around legacy
  `PaymentIntentID`.
- Added parity coverage comparing the legacy and order/attempt readers for
  open, paid, failed, canceled, expired, retry, and superseded states, including
  payment lists and latest-open checkout lookup.
- No runtime read model was flipped, no `/pay` behavior changed by default, no
  `--apply` command was run, and fulfillment/live sends stayed disabled.

Slice 7S: payment read shadow audit.

- Added a read-only admin parity command:
  `snailmail-admin payments order-attempts parity`.
- The audit compares legacy `payment_intents` reads with shadow
  `MailOrder` / `PaymentAttempt` reads for individual payment views, latest-open
  lookup, presentation state, current/latest attempts, and historical attempt
  lists.
- The audit suppresses side effects while comparing: it does not flip
  `SNAILMAIL_PAYMENT_READ_MODEL`, create missing checkout links, expire
  checkout links, run backfill `--apply`, alter `/pay`, or touch fulfillment.
- Added coverage for open, paid, failed, canceled, expired, retry,
  superseded, latest-open, and historical attempt parity.
- Added
  `docs/payment-read-shadow-audit-staging-runbook-2026-05-31.md` as the
  operator path for preserving staging shadow-mode evidence after Platform
  deploys current `main`.

Slice P1: platform staging/release foundation.

- Added `docs/staging-release-foundation.md` as the minimum staging target and
  environment contract for unblocking Web Checkout's real backfill dry-run.
- The recommended target follows the existing Fly.io deployment direction, but
  no real staging app, database, or backup source is currently provisioned or
  discoverable from this repo/session.
- Added `docs/staging-order-attempt-backfill-run-record-template.md` so
  operators have an exact place to record the release commit, target, redacted
  database source, backup/snapshot source and ID, safety flags, and dry-run
  output.
- Staging remains blocked on owner-side inputs: app target, Postgres target,
  restorable backup/snapshot, test-mode Stripe/Lob secrets as needed, and log
  retention access.
- No `--apply` command was run, no read model was flipped, and
  `SNAILMAIL_FULFILLMENT_LIVE_SENDS` remains blocked.

Slice P2: concrete Fly staging provisioning proposal.

- Added `docs/fly-staging-provisioning.md` plus
  `deploy/fly/staging/fly.toml` and `deploy/fly/staging/Dockerfile` as the
  reviewable Fly staging proposal.
- Proposed exact names: Fly app `snailmail-staging`, Managed Postgres cluster
  `snailmail-staging-pg`, primary region `iad`, and database secret
  `SNAILMAIL_DATABASE_URL`.
- The active Fly config runs only the API process group and packages
  `snailmail-admin` for one-shot in-environment operator commands. SSH/TUI and
  worker process groups remain intentionally absent until separately approved.
- Documented owner-approved Postgres create/attach steps, secret names only,
  Managed Postgres backup capture/list commands, first no-op verification, and
  the exact Web Checkout dry-run command path.
- No Fly apps, databases, deploys, secrets, `--apply`, read-model flips, or
  fulfillment enablement were performed.

Slice P3: Fly staging cost checkpoint.

- Added `docs/fly-staging-cost-note.md` as the owner approval checkpoint before
  provisioning.
- Current estimate for the exact proposed staging footprint is roughly
  `$43/month`: one always-on `shared-cpu-1x` 256MB API Machine in `iad`, plus
  Fly Managed Postgres Basic and 10GB storage.
- The note calls out that Managed Postgres is the immediate cost center, while
  SSH/TUI, worker, Lob smoke, dedicated IPs, custom domains, support plans, and
  extra services can be deferred.
- Preserved the cheaper single-node unmanaged Fly Postgres estimate as rejected
  historical context only; it is not the accepted staging or production path.
- No Fly resources, secrets, deploys, `--apply`, read-model flips, or
  fulfillment enablement were performed.

Slice P4: full Fly staging architecture acceptance.

- Updated the platform docs to mark Option A, full Fly, as accepted: Fly
  compute plus Fly Managed Postgres.
- Documented that DigitalOcean, external Postgres, Railway, Render, Supabase,
  VPS, and unmanaged Fly Postgres are not the launch path.
- Locked the staging runbook to exact values: Fly org `stamps.sh`, app
  `snailmail-staging`, Managed Postgres cluster `snailmail-staging-pg`, region
  `iad`, and database secret `SNAILMAIL_DATABASE_URL`.
- The owner created the dedicated Fly org `stamps.sh`; production-bound Fly
  resources should not be created in a personal Fly org.
- Added the Web Checkout dry-run handoff values for cluster ID, backup ID,
  public base URL, database URL source, and admin command path.
- Kept cost transparency while making the cheaper unmanaged Postgres option a
  rejected historical note, not an active fallback.
- No Fly resources, secrets, deploys, `--apply`, read-model flips, live Lob
  sends, fulfillment enablement, or worker-loop commands were performed.

Slice P5: real Fly staging provisioning.

- Created the Fly staging app `snailmail-staging` in the dedicated `stamps.sh`
  org, whose `flyctl` slug is `stamps-sh`.
- Created the Fly Managed Postgres cluster `snailmail-staging-pg` in `iad` on
  the `basic` plan with 10GB storage and attached it to the staging app as the
  `SNAILMAIL_DATABASE_URL` app secret.
- Deployed commit `9c21f4b` as image
  `registry.fly.io/snailmail-staging:deployment-01KSX54ATS86ZAFQAXZSGEF2DV`;
  Fly release version `2`, release ID `L4gbaJ933MmgDHgQjjLNJMv8l`.
- Verified `https://snailmail-staging.fly.dev/healthz` returns `ok`, Fly health
  is `1/1` passing, the admin binary is available in-environment, and a
  fulfillment read-only list command returns `no fulfillment submissions
  matched`.
- Captured completed full MPG backup
  `backup_1780169032_0613dc5345dbf5d0` before handing off to Web Checkout.
- No SSH/TUI process group, worker loop, live Lob send, fulfillment enablement,
  Web Checkout `--apply`, or payment read-model flip was run.
- Durable provisioning evidence lives in
  `docs/fly-staging-provisioning-run-2026-05-30.md`.

Slice P6: production environment planning.

- Added `docs/production-environment-plan.md` to turn the proven Fly staging
  topology into a production provisioning and cutover plan.
- Proposed production names: Fly app `snailmail-production`, Managed Postgres
  cluster `snailmail-production-pg`, org `stamps.sh`, region `iad`, and public
  base URL `https://stamps.sh`.
- Planned production process groups: always-on `api` and `sshd`, one-shot
  `admin`, and deferred/scaled-zero `worker`. Fulfillment enablement, worker
  loop, and live sends remain blocked.
- Documented DNS and routing for `stamps.sh`, `www.stamps.sh`, optional
  `ssh.stamps.sh`, public HTTPS, raw SSH/TCP on port `23234`, Stripe webhook
  `https://stamps.sh/webhooks/stripe`, backup/restore posture, log retention
  posture, and production-plus-staging cost estimate.
- No production Fly app, database, IP, DNS record, certificate, provider
  endpoint, secret, worker loop, live-send setting, `--apply`, or read-model
  flip was created or changed.

Slice P7: staging deploy/update from integrated main.

- Preserved `docs/staging-main-deploy-update-2026-05-30.md`.
- Deployed current `main` commit `9aeb868` to `snailmail-staging` with the
  staging Fly config and rolling strategy.
- Recorded Fly release version `9`, release ID `nRqjnzJmmaOq8HpynyJoAwK5V`,
  and image
  `registry.fly.io/snailmail-staging:deployment-01KSXK9M1HJMWJV1CH5M3E0BED`.
- Verified API health, public web pages, Stripe success/cancel pages, public
  SSH reaching the Go/Wish auth path, Stripe test-mode webhook endpoint
  configuration, and runtime guardrails.
- No production resources were created, no worker loop or fulfillment was
  enabled, no live sends were enabled, no `--apply` command was run, and no
  payment read model was flipped.

Slice P8: staging deploy/update for main commit 90a9774.

- Preserved `docs/staging-main-90a9774-deploy-2026-05-31.md`.
- Deployed current `main` commit `90a9774` to `snailmail-staging` with the
  staging Fly config and rolling strategy after the Address, Fulfillment, Web
  Checkout, and Public Web merges advanced `main`.
- Recorded Fly release version `10`, release ID `A4VqvYA66NGVkHg33Kxk6vx7Q`,
  and image
  `registry.fly.io/snailmail-staging:deployment-01KSXQF9E25WSQTZEJPD65E38F`.
- Verified API health, public web pages, Stripe success/cancel pages, public
  SSH reaching the Go/Wish auth path, Stripe test-mode webhook endpoint
  configuration, legacy-default payment read model, and runtime guardrails.
- No production resources were created, no worker loop or fulfillment was
  enabled, no live sends were enabled, no `--apply` command was run, and no
  payment read model was flipped.

Slice P9: staging deploy/update for main commit 88f41dd.

- Preserved `docs/staging-main-88f41dd-deploy-2026-05-31.md`.
- Deployed current `main` commit `88f41dd` to `snailmail-staging` with the
  staging Fly config and rolling strategy after the next integration batch
  advanced `main`.
- Recorded Fly release version `11`, release ID `DD1znLMGG6J1jF9aglwQAlR7Y`,
  and image
  `registry.fly.io/snailmail-staging:deployment-01KSXVZ8116MVBG2CHXJWJMG2J`.
- Verified API health, updated homepage and public web pages, Stripe
  success/cancel pages, public SSH reaching the Go/Wish auth path, Stripe
  test-mode webhook endpoint configuration, legacy-default payment read model,
  and runtime guardrails.
- No production resources were created, no worker loop or fulfillment was
  enabled, no live sends were enabled, no `--apply` command was run, and no
  payment read model was flipped.

Slice P10: staging deploy/update for main commit b8e159e.

- Preserved `docs/staging-main-b8e159e-deploy-2026-05-31.md`.
- Deployed current `main` commit `b8e159e` to `snailmail-staging` with the
  staging Fly config and rolling strategy after the Public Web and Fulfillment
  merges advanced `main`.
- Recorded Fly release version `12`, release ID `0Jl3BPp228zlQT47AKn5MZwnj`,
  and image
  `registry.fly.io/snailmail-staging:deployment-01KSXZT2492Y8CE1K06D42K5Q8`.
- Verified API health, public web pages, homepage copy-button behavior in
  headless Chrome, Stripe success/cancel pages, public SSH reaching the Go/Wish
  auth path, Stripe test-mode webhook endpoint configuration, legacy-default
  payment read model, and runtime guardrails.
- No production resources were created, no worker loop or fulfillment was
  enabled, no live sends were enabled, no `--apply` command was run, and no
  payment read model was flipped.

Slice 7T: staging payment read-model flip preparation.

- Prepared the narrow Web Checkout runtime read flip for Fly staging by setting
  `SNAILMAIL_PAYMENT_READ_MODEL=order_attempt` in
  `deploy/fly/staging/fly.toml`.
- Added `docs/payment-read-model-staging-flip-runbook-2026-05-31.md` with the
  exact staging deploy command, pre/post parity audits, active env check,
  rollback command path, and stop-the-line criteria.
- Legacy `payment_intents` remains the rollback read model; the slice does not
  change `/pay`, run backfill `--apply`, enable fulfillment, or broaden web
  checkout/account behavior.

Slice P11: staging payment read-model flip and Lob test-mode secret prep.

- Preserved `docs/payment-read-model-staging-flip-report-2026-05-31.md`.
- Captured fresh Fly Managed Postgres full backup
  `backup_1780229241_b7ce6ac73631d1c8` for cluster
  `snailmail-staging-pg` before the flip.
- Ran limited and full payment read parity before deploy; both reported
  `mismatches: 0` across three payment views and two latest-open comparisons.
- Set the staging Fly secret `LOB_API_KEY` from the local operator test-mode
  value without printing or committing the secret; runtime checks report
  `LOB_API_KEY_MODE=test`.
- Deployed current `main` commit `0a21e4b` to `snailmail-staging` with
  `SNAILMAIL_PAYMENT_READ_MODEL=order_attempt`, producing Fly release version
  `15`, release ID `JLxbo4k22JZxnTapJYkO427NA`, and image
  `registry.fly.io/snailmail-staging:deployment-01KSYZ06AYH8SJHCGDE1ZFDYFT`.
- Confirmed the running API process reports
  `payment_read_model=order_attempt`, startup logs show `order_attempt` for
  both `api` and `sshd`, and API health passed.
- Reran limited and full payment read parity after deploy; both reported
  `mismatches: 0`.
- Kept fulfillment disabled, worker loop disabled, live sends disabled, and
  default fulfillment provider `fake`; the next Fulfillment proof can use an
  explicit operator override with `SNAILMAIL_FULFILLMENT_PROVIDER=lob`.
- No production resources were created, no live Lob sends were enabled, no
  worker loop was started, no fulfillment action was run, and no backfill
  `--apply` was run.

Slice P12: staging deploy/update for main commit 1f16050 and provider-test posture.

- Preserved `docs/staging-main-1f16050-deploy-2026-05-31.md`.
- Preserved `docs/staging-provider-test-posture-2026-05-31.md`.
- Deployed current `main` commit `1f16050` to `snailmail-staging` with the
  staging Fly config and rolling strategy after the payment return page
  restyle plus TUI/public web accent polish landed.
- Recorded Fly release version `16`, release ID `DD1znLMGG6J1jF9jGevLBABPY`,
  and image
  `registry.fly.io/snailmail-staging:deployment-01KSZ03EZZZD55QCBW3FEDM4TW`.
- Verified API health, public web pages, Stripe fallback return pages, invalid
  token checkout return-page no-store behavior, payment return visual/status
  signals in headless Chrome, `payment_read_model=order_attempt`, and runtime
  guardrails.
- Confirmed `LOB_API_KEY_MODE=test` by mode only; no secret values were printed
  or committed.
- Documented the next coordinated staging path for
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob` while keeping the current staging
  address provider on `fake`.
- No production resources were created, no live Lob sends were enabled, no
  worker loop was started, no fulfillment action was run, and no backfill
  `--apply` was run.

Slice P13: staging Lob address validation and Stripe Checkout branding.

- Preserved
  `docs/staging-main-5a9f1ca-lob-stripe-deploy-2026-05-31.md`.
- Added hosted Stripe Checkout `branding_settings` support for Checkout Session
  creation and configured Fly staging to request display name `stamps.sh`,
  near-black background `#050505`, button/accent `#e5483e`, rectangular
  styling, and `inconsolata` for test-mode hosted Checkout.
- Switched Fly staging address validation to
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob` with `LOB_API_KEY_MODE=test` and
  `LOB_API_BASE_URL=unset`.
- Deployed from current `main` baseline `5a9f1ca` plus the staging-only
  branding/address config commit `2afeaed`, producing Fly release version `17`,
  release ID `e03j7MNppPA38TDXpw2ypNgm`, and image
  `registry.fly.io/snailmail-staging:deployment-01KSZ29CCX2GMQ41VDWN3AQCET`.
- Verified API health, public pages, SSH/TUI TCP ingress, unsigned Stripe
  webhook rejection, admin no-op, payment read parity spot check,
  `payment_read_model=order_attempt`, `address_provider=lob`, Stripe and Lob
  test-mode secret modes, no-store dark payment return pages, and fresh unpaid
  hosted Stripe Checkout branding evidence.
- Kept fulfillment disabled, worker loop disabled, live sends disabled,
  production untouched, and did not reuse the previous paid staging order for
  Fulfillment because it lacked an approved recipient validation snapshot.

Slice P14: staging deploy/update for main commit e70bdae.

- Preserved `docs/staging-main-e70bdae-deploy-2026-06-01.md`.
- Deployed current `main` commit `e70bdae` to `snailmail-staging` after the
  Address evidence classifier and Fulfillment `submit-lob-test` diagnostics
  were merged.
- Recorded Fly release version `19`, release ID
  `vOjyazkKK28j5u9kKmoP7y1m`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT1M29JH3HTQZES6ZP0Q8EXH`.
- Verified API health, Fly machine checks, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `LOB_API_BASE_URL=unset`,
  and the runtime fulfillment guardrails.
- Confirmed the deployed admin binary advertises
  `snailmail-admin fulfillment submissions submit-lob-test`, so Fulfillment's
  next Lob test-mode diagnostics are present in staging.
- No production resources were created, no provider secrets were changed, no
  live Lob sends were enabled, no worker loop was started, and no backfill
  `--apply` was run.

Slice P15: staging deploy/update for main commit 949dc0c.

- Preserved `docs/staging-main-949dc0c-deploy-2026-06-01.md`.
- Deployed current `main` commit `949dc0c` to `snailmail-staging` after the
  TUI minimal-keystroke flow and the integration patch routing TUI progression
  through the app address-continue boundary were merged.
- Recorded Fly release version `20`, release ID
  `51azqDBYY72aRcNR7KmJOkwM8`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT1TEQTPWZQXKTREQNVK9H0F`.
- Verified API health, SSHD TCP ingress, Fly machine checks,
  `payment_read_model=order_attempt`, `address_provider=lob`,
  `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  `LOB_API_BASE_URL=unset`, and the runtime fulfillment guardrails.
- No production resources were created, no provider secrets were changed, no
  live Lob sends were enabled, no worker loop was started, and no backfill
  `--apply` was run.

Slice P16: staging deploy/update for main commit 130d79e.

- Preserved `docs/staging-main-130d79e-deploy-2026-06-01.md`.
- Deployed current `main` commit `130d79e` to `snailmail-staging` after the
  integrated address cleanup merged: Lob US Verification test-mode fixture
  request shape, arbitrary test-key address fail-closed behavior, and editable
  blocked/unavailable Sender/Recipient fields.
- Recorded Fly release version `23`, release ID
  `nRqjnzJmmaOq8HzPZBVpwZ9b7`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT1X9WVN7FTGCDXRFCA57RSM`.
- Verified API health `ok`, SSHD TCP ingress plus public SSH key exchange to
  the Go SSH server, Fly machine checks, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  `LOB_API_BASE_URL=unset`, and the runtime fulfillment guardrails.
- Ran the Address Lob fixture smoke command in staging. It passed with
  `deliverable` as `deliverable` / `auto_continue`, `missing_unit` and
  `incorrect_unit` as correction choice states, `undeliverable_block_match` as
  `block_undeliverable`, and the arbitrary real-looking case as
  `provider_unavailable` with `lob_test_fixture_required`.
- No production resources were created, no provider secrets were changed, no
  live Lob sends were enabled, no worker loop was started, no production
  payment settings were changed, and no backfill `--apply` was run.

Slice P17: production pre-cutover readiness.

- Added `docs/production-precutover-readiness-runbook-2026-06-01.md` as the
  next production-readiness runbook from the accepted full-Fly production plan.
- Added `deploy/fly/production/fly.toml` as the reviewed production config
  proposal for one `api` process, one `sshd` process, no worker process,
  API-owned migrations, fake address/fulfillment providers, and disabled
  fulfillment/live-send guardrails.
- Prepared the production provisioning run record for `snailmail-production`
  and `snailmail-production-pg`, including accepted Fly org/region/app values,
  app/database/IP/cert command shapes, secret names only, runtime guardrails,
  and explicit stop lines for provisioning, deploy, DNS, Stripe, and secrets.
- Recommended central log export via a dedicated Fly Log Shipper app scoped to
  `logs.snailmail-production.>`, with Better Stack/Logtail as the simplest
  first sink unless the owner already has an approved Vector-supported sink.
- Prepared a non-production restore drill using a temporary Fly Managed
  Postgres restore target, count-only validation, no provider writes, no mail
  sends, and explicit cleanup evidence.
- Prepared production SSH host-key persistence and fingerprint recording, plus
  a Stripe test-mode private production webhook setup runbook for
  `https://stamps.sh/webhooks/stripe`.
- No production resources were created, no deploy was run, no DNS was changed,
  no production secrets were set, no live sends were enabled, and no worker
  loop was started.

Slice P18: staging release-candidate deploy for main commit f706dc8.

- Preserved `docs/staging-main-f706dc8-deploy-2026-06-01.md`.
- Deployed integrated `main` commit `f706dc8` to `snailmail-staging` so Address
  can run `structured-lob-proof`, SSHD/API have the card-only `stamps.sh
  letter` Stripe Checkout params, TUI launch-path structured address QA fixes
  are available for live SSH testing, and Fulfillment has an exact integrated
  release for the next preflight evidence pass.
- Recorded Fly release version `25`, release ID
  `9zA0gKNwwbBAqT3B3ZB7Rlb6`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT27GGPHJWE0T2JCQ21HNTHN`.
- Verified API health `ok`, Fly machine checks for `api` and `sshd`, SSHD TCP
  ingress on port `23234`, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Confirmed the deployed `snailmail-admin` binary includes
  `snailmail-admin address validations structured-lob-proof
  --confirm-lob-test-mode`; Platform did not execute the proof command in this
  deploy slice.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no live Lob sends were enabled, no worker loop was started, and no backfill
  `--apply` was run.

Slice P19: staging deploy/update for main commit 3c2ab23.

- Preserved `docs/staging-main-3c2ab23-deploy-2026-06-01.md`.
- Deployed integrated `main` commit `3c2ab23` (`Merge TUI launch hydration
  fix`) to `snailmail-staging`, including Web Checkout `cf4da95` for Stripe
  Checkout Link display suppression plus expired checkout parity
  normalization, TUI/UX `b67de28` for post-splash sender profile hydration,
  and latest merged Address/Fulfillment staging evidence docs.
- Recorded Fly release version `26`, release ID
  `RGb7R06QQkobJSkYDQve9xvBR`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT2AWANE069H2RJAT6RDQHN6`.
- Verified API health `ok`, Fly machine checks for `api` and `sshd`, public
  SSH TCP `23234` reaching the Go/Wish auth boundary before expected publickey
  rejection, `payment_read_model=order_attempt`, `address_provider=lob`,
  `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`, and fulfillment
  guardrails disabled.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no live Lob sends were enabled, no worker loop was started, and no backfill
  `--apply` was run.

Slice P20: staging deploy/update for main commit 045d7b1.

- Preserved `docs/staging-main-045d7b1-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `045d7b1` (`Merge finalized TUI address
  flow`) to `snailmail-staging`, including the finalized Sender/Recipient
  structured address decision flow and reviewer patch `1c66458` keeping up/down
  field navigation active during blocked or needs-choice address states.
- Recorded Fly release version `28`, release ID
  `3Ao2wbV00g5oQUDOb1wqJ7Zoe`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT4AET5R0E2KEMNCDC5DBJ3S`.
- Verified API health `ok`, Fly machine checks for `api` and `sshd`, public
  SSH TCP `23234` reaching the Go/Wish auth boundary before expected publickey
  rejection, `payment_read_model=order_attempt`, `address_provider=lob`,
  `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`, and fulfillment
  guardrails disabled.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no fulfillment enablement was changed, no live Lob sends were enabled, no
  worker loop was started, and no backfill `--apply` was run.

Slice P21: production observability and owner-access proof.

- Preserved `docs/production-observability-owner-access-proof-2026-06-02.md`.
- Added `deploy/fly/production-log-shipper/fly.toml` as the concrete Fly Log
  Shipper config proposal for `snailmail-production-log-shipper`, scoped to
  `logs.snailmail-production.>` with no public service exposure.
- Recorded non-invasive DNS/mail-routing evidence for `stamps.sh`; Porkbun MX
  forwarding exists, but `support@stamps.sh` receipt/reply and owner/backup
  access remain unverified until the owner performs the external email proof.
- Converted the Launch Operations owner-access checklist into a redacted
  access matrix for Fly, Fly Managed Postgres, Stripe, Lob, DNS, GitHub,
  central logs, uptime checks, support inbox/tool, and incident channel.
- Proposed Better Stack Logs plus Better Stack Uptime as the smallest
  owner-operable observability path, with exact monitor definitions for HTTPS
  `/healthz`, public web, and SSH TCP `23234`.
- No production resources were created, no DNS was changed, no production or
  provider secrets were changed, no central log app or uptime monitor was
  created, no fulfillment enablement was changed, no live Lob sends were
  enabled, and no worker loop was started.

Slice P22: staging deploy/update for main commit 4d23fda.

- Preserved `docs/staging-main-4d23fda-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `4d23fda` (`Merge TUI v28 launch QA copy
  polish`) to `snailmail-staging`, including `mail_...` support lookup,
  address-validation support summaries, pre-provider fulfillment cancellation,
  final public copy, and TUI v28 polish.
- Recorded Fly release version `29`, release ID
  `YgoYklRLL8Xo3f0Bn8LkjOPJ`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT4CSEWJ4NEKSGF79A31J860`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Ran the real Postgres store contract at the exact deployed commit against a
  local Docker Postgres scratch database
  `snailmail_contract_20260602_4d23fda`, with the database URL redacted. The
  contract passed. Live staging and production Postgres data were not used.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no fulfillment enablement was changed, no live Lob sends were enabled, no
  worker loop was started, no support cancel `--apply` was run, and no backfill
  `--apply` was run.

Slice P23: staging deploy/update for main commit 7893090.

- Preserved `docs/staging-main-7893090-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `7893090` (`Record PDF preview product
  decision`) to `snailmail-staging`, including the Account sender-profile arrow
  navigation fix, repo-owned deterministic Lob PDF rendering,
  `address_placement=top_first_page`, body-only PDF artifacts with a first-page
  Lob reserve, and the PDF preview product decision in
  `docs/lob-letter-rendering-contract.md`.
- Recorded Fly release version `30`, release ID
  `xabBGzjKK3Ob0TaKx6kRQ0RgM`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT4NQ16J0GVMT8AX193QXYPT`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Verified the deployed `snailmail-admin` binary still exposes
  `fulfillment submissions submit-lob-test --submission-id ID
  --confirm-lob-test-mode`; Platform did not run the diagnostic submit command
  in this deploy slice.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no fulfillment enablement was changed, no live Lob sends were enabled, no
  worker loop was started, no support cancel `--apply` was run, no
  `submit-lob-test` command was run, and no backfill `--apply` was run.

Slice P24: staging deploy/update for main commit 0bbb91c.

- Preserved `docs/staging-main-0bbb91c-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `0bbb91c` (`Merge TUI PDF preview plan and
  arrow QA`) to `snailmail-staging`, including the first-party PDF preview
  route at `/pay/{token}/preview`, TUI display of the exact PDF preview URL
  beside the first-party payment link, and the TUI exact PDF preview plan docs.
- Recorded Fly release version `31`, release ID
  `JLxbo4k22JZxnTvvOPDxo7BY2`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT4TGDG3MAK9FY0W496HVQHY`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Verified `/pay/<redacted-invalid-token>/preview` on staging returns `410`
  with `Cache-Control: no-store`, no-index/no-referrer/nosniff headers, and no
  checkout token or PDF bytes recorded in docs.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no fulfillment enablement was changed, no live Lob sends were enabled, no
  worker loop was started, no PDF bytes were fetched or recorded, no checkout
  token was recorded, no support cancel `--apply` was run, no
  `submit-lob-test` command was run, and no backfill `--apply` was run.

Slice P25: staging deploy/update for main commit 859e09d.

- Preserved `docs/staging-main-859e09d-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `859e09d` (`Record staging deploy for main
  0bbb91c`) to `snailmail-staging`, including the TUI control-rune Tab
  dispatch fix, pending checkout-link reservation fix, checkout after Lob
  canonical address normalization fix, clearer address-gate recovery in the
  TUI, and v31 preview-route deploy evidence.
- Recorded Fly release version `34`, release ID
  `Knyl6AYppR5yqCoKP175RXZv`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT4ZB7DZ653NPQ33R4WZYH02`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Verified `/pay/not-a-real-token/preview` returns `410` with
  `Cache-Control: no-store`, no-index/no-referrer/nosniff headers, and
  unavailable/expired copy.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no fulfillment enablement was changed, no live Lob sends were enabled, no
  worker loop was started, no PDF bytes were fetched or recorded, no checkout
  token was recorded, no support cancel `--apply` was run, no
  `submit-lob-test` command was run, and no backfill `--apply` was run.

Slice P26: staging deploy/update for main commit 5291e87.

- Preserved `docs/staging-main-5291e87-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `5291e87` (`Add staging checkout PDF
  preview proof v34`) to `snailmail-staging`, including the tiny PDF footer
  brand mark, TUI payment-screen `top gap = mailing window` copy,
  first-page-only Lob reserve and page 2+ margin renderer tests, Launch Ops
  access/monitoring gates, and v34 Address/Web proof docs.
- Recorded Fly release version `35`, release ID
  `p2xOXzMKKYnx1C1aRBjL4ZDl`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT51DT18MJQDZJ4JRE7JF4SR`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Verified `/pay/not-a-real-token/preview` returns `410` with
  `Cache-Control: no-store`, no-index/no-referrer/nosniff headers, and
  unavailable/expired copy.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no fulfillment enablement was changed, no live Lob sends were enabled, no
  worker loop was started, no PDF bytes were fetched or recorded, no checkout
  token was recorded, no support cancel `--apply` was run, no
  `submit-lob-test` command was run, and no backfill `--apply` was run.

Slice P27: staging deploy/update for main commit d3d0513.

- Preserved `docs/staging-main-d3d0513-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `d3d0513` (`Move checkout preview link into
  Stripe`) to `snailmail-staging`, keeping the first-party preview route while
  moving the customer-facing exact PDF preview link into hosted Stripe Checkout
  copy.
- Recorded Fly release version `36`, release ID
  `OPOl42Nkk3GOmHnJwzlvPngLv`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT53D6ZSVYB71BHR8FQS60JA`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Verified `/pay/not-a-real-token/preview` returns `410` with
  `Cache-Control: no-store`, no-index/no-referrer/nosniff headers, and
  unavailable/expired copy.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no fulfillment enablement was changed, no live Lob sends were enabled, no
  worker loop was started, no PDF bytes were fetched or recorded, no checkout
  token was recorded, no support cancel `--apply` was run, no
  `submit-lob-test` command was run, and no backfill `--apply` was run.

Slice P28: staging deploy/update for main commit 1db209d.

- Preserved `docs/staging-main-1db209d-deploy-2026-06-02.md`.
- Deployed integrated `main` commit `1db209d` (`Record private proof closure
  blockers`) to `snailmail-staging`, including the private-proof closure
  blocking evidence already merged on `main`.
- Recorded Fly release version `37`, release ID
  `Nj7oGMlVVpZ7JTo2Q8A8PpVK`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT5FYDVP84ASHKJTMEE1G4A8`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Verified `/pay/not-a-real-token/preview` returns `410` with
  `Cache-Control: no-store`, no-index/no-referrer/nosniff headers, and
  unavailable/expired copy.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no runtime code/config or provider behavior was changed by Platform in this
  slice, no fulfillment enablement was changed, no live Lob sends were enabled,
  no worker loop was started, no PDF bytes were fetched or recorded, no
  checkout token was recorded, no support cancel `--apply` was run, no
  `submit-lob-test` command was run, and no backfill `--apply` was run.

Slice P29: staging deploy/update for main commit 41485bd.

- Preserved `docs/staging-main-41485bd-deploy-2026-06-03.md`.
- Deployed integrated `main` commit `41485bd` (`Finalize launch write flow`) to
  `snailmail-staging`, including the finalized TUI launch Write flow,
  Stripe-owned `Letter Preview`, production public route smoke coverage,
  address Postgres regression evidence, Web Checkout v37 preview proof
  evidence, and Launch Ops refined private-proof blockers.
- Recorded Fly release version `38`, release ID
  `nRqjnzJmmaOq8HpKjAQz9oyp5`, and image
  `registry.fly.io/snailmail-staging:deployment-01KT5J276Z0Q0MTHKSWMN7Z51X`.
- Verified API health `ok`, public pages `200`, Fly machine checks for `api`
  and `sshd`, public SSH TCP `23234` reaching the Go/Wish auth boundary before
  expected publickey rejection, `payment_read_model=order_attempt`,
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `STRIPE_SECRET_KEY_MODE=test`,
  and fulfillment guardrails disabled.
- Verified `/pay/not-a-real-token/preview` returns `410` with
  `Cache-Control: no-store`, no-index/no-referrer/nosniff headers, and
  unavailable/expired copy.
- No production resources were created, no DNS was changed, no production
  secrets or payment settings were changed, no provider secrets were changed,
  no runtime code/config or provider behavior was edited by Platform in this
  deploy-evidence slice, no fulfillment enablement was changed, no live Lob
  sends were enabled, no worker loop was started, no PDF bytes were fetched or
  recorded, no checkout token was recorded, no support cancel `--apply` was
  run, no `submit-lob-test` command was run, and no backfill `--apply` was run.

Slice Address-v34-canonical-normalization-proof: staging evidence for the
canonical address normalization fix.

- Preserved
  `docs/address-canonical-normalization-v34-staging-proof-2026-06-02.md`.
- Ran the deployed `snailmail-admin address validations structured-lob-proof
  --confirm-lob-test-mode` command on Fly staging release `v34`, with
  `address_provider=lob`, `LOB_API_KEY_MODE=test`, `LOB_API_BASE_URL=unset`,
  and Postgres storage.
- Recorded exactly two explicit Lob test-mode validation snapshots: one
  recipient and one return address. Saved-recipient reuse and return-address
  review created zero duplicate snapshots.
- Re-ran redacted `payments orders detail` support-summary output against known
  staging orders and confirmed safe labels only, including `stale_mismatch`,
  `missing`, and `standardized_for_mailing`, with a no-address-text leak scan
  result of `no_address_text_detected`.
- Ran focused local app/TUI tests covering the no-comma Lob-like canonical
  address checkout path, unchanged canonical reuse without provider retry, and
  redacted support-summary labels. No checkout tokens, full addresses, provider
  payloads, raw provider IDs, secrets, production config, autocomplete, or
  fulfillment gates were changed.

Slice Address-postgres-regression-evidence: launch-frozen address regression
evidence against the scratch Postgres target.

- Preserved `docs/address-postgres-regression-evidence-2026-06-03.md`.
- Ran the full `TestStoreContractPostgres` suite against the local disposable
  scratch Postgres container, including structured address fields, contact
  validation metadata, return-address lifecycle, address-validation approvals,
  usage buckets, and order/payment validation references.
- Ran temporary uncommitted Postgres smokes for app-level canonical
  selected-address reuse and saved-recipient reuse. The counting Lob-shaped
  provider stayed at one call after canonical structured reuse and saved
  recipient reuse, proving zero duplicate provider calls.
- Ran temporary uncommitted Postgres smokes for `payments orders detail` and
  `payments orders support-lookup`, proving support-summary fields remain
  redacted and operator output does not include full address lines, letter
  bodies, checkout URLs, or raw provider-like IDs.
- Removed temporary evidence tests before commit. No deliverability logic,
  autocomplete, provider switching, fulfillment gates, production config, or UX
  behavior changed.

## UI/Backend Gaps

The current TUI now previews several product surfaces before the backend fully
supports them. Keep these visible in planning so the UI does not drift into
false promises:

- Sender profile: the TUI now treats sender name, return address, and optional
  contact email as the saved sender profile. The profile is backed by the app
  return-address boundary, can be managed from Account Profile, and is promoted
  directly inside `write / sender` when missing, unchecked, or stale. The saved
  profile email field is separate from the active draft email field:
  Account Profile edits the persistent profile value, while Write uses that
  value only as a default for a new or refreshed draft.
- Return address: Account Profile still has the permanent return-address
  management home with explicit validation/approval and canonicalization.
  Because Lob requires a `from` address for mail submission, Write keeps return
  address setup visible before payment instead of making users hunt through
  Account mid-draft. Broader account preferences are still intentionally not
  available.
- Structured address entry: Write now uses compact terminal-native address
  fields for sender return address and recipient address instead of primary
  multiline address blobs. The visible fields are name, street 1, optional
  street 2, city, state, and ZIP; country is hidden/defaulted to `US` for the
  current launch scope. `tab` remains the forward Write progression key, while
  `up/down` move between single-line Sender/Recipient structured fields as a
  local field-navigation affordance. Missing required fields keep focus on the
  exact field, and validation runs only after required fields are present. The
  TUI still composes these fields into the normal letter-format address string
  before calling app services; it does not classify provider evidence or bypass
  the app address decision boundary. The compact labels and input widths are
  tuned for a default macOS Terminal-sized window so first-send sender/recipient
  fields remain visible at roughly 80x24.
- Address-check customer copy: TUI surfaces should use product language such as
  `Address checked`, `Address standardized for mailing`,
  `Use suggested address`, `Address could not be verified`, and
  `Address check unavailable; keep editing or retry`. Avoid customer-facing
  `ready`, `needs check`, `validation`, `provider`, `canonical`, or `approved`
  labels. Sender and recipient names are user text; address checks may update
  selected mailing addresses but must not rewrite visible name casing.
- Saved-recipient source behavior: applying a saved recipient, or saving the
  current recipient with `ctrl+s`, makes that saved row the active source for the
  current draft. If address check/reuse/accept later succeeds while the active
  saved recipient is unchanged, the TUI calls the app contact boundary to attach
  or save the approved checked address and refreshes the address book. Typing
  into any recipient field after applying/saving clears that mutation source
  until the user explicitly saves or updates the recipient again.
- First-send recovery: saving the sender profile from `write / sender` uses the
  visible email field together with sender name and return address, and
  does not run address validation. `tab` from the email field calls the app
  return-address continue/reuse/check boundary and advances only when safe.
  Reconnecting can resume open payment attempts through the payment read model;
  visible draft resume/discard is still intentionally absent until the app
  exposes a draft recovery read model.
- Account IA: the account tab now uses a single-active-focus model. A left
  Account menu selects profile, address book, letters, and identity; the
  content area renders only the selected section. `enter`/right enters profile,
  address book, or letters, `esc`/left returns to the menu, and detail views
  stay inside Account. `p` is reserved for relevant order payment actions such
  as `continue payment` or `retry payment`.
- Identity: Account shows read-only SSH/local session state without promising
  launch-missing account controls. Future account email, SSH-key management,
  recovery, and audit surfaces still need explicit app read/write models.
- Saved recipients: recipient compose can save the current recipient via
  `ContactService.SaveFromDraft`, Account shows the durable address book, and
  saved recipients can be used from compose only after the user explicitly
  moves right into the saved-recipient picker, or reused from Account. `tab`
  now moves the manual Write flow forward from recipient name through structured
  address fields to the letter, while right enters the picker and left/esc
  returns from the picker to the form without applying anything. Approved
  address checks are reused through durable contact validation metadata, and
  saved recipients show `checked` when the approved address still matches. If
  approval happens after selecting a saved recipient, the TUI keeps the source
  contact ID, calls `ContactService.AttachApprovedAddressValidation`, refreshes
  contacts, and reuses that checked state without passive provider calls. If
  approval canonicalizes the recipient, the selected contact is updated through
  `ContactService.SaveContact` with `AddressValidationID` only when the
  validation still corresponds to the original source contact. There is visible
  list windowing for over-capacity address books. Repeated saves of the same
  normalized recipient are treated as already saved in the TUI. Account edits a
  selected recipient in `account / address book / edit` through
  `ContactService.SaveContact` with the existing contact ID; this stays inside
  Account and does not detour into Write. Account delete uses
  `ContactService.DeleteContact(ctx, userID, contactID)` with an explicit
  confirmation screen, then refreshes the address book with sane selection.
- Manual QA: use `docs/tui-account-manual-qa.md` for Account, order detail,
  payment action, and address-book verification.
- Deferred TUI polish critique: `docs/tui-ux-polish-backlog.md` captures the
  remaining footer, saved-recipient picker, internal-ID, and draft/autosave
  critique. The first Account/focus polish slice implemented the single active
  Account menu/content model. The first customer-copy polish pass now hides raw
  user, draft, payment, and artifact identifiers from normal TUI surfaces,
  replacing them with short `mail_...` references where a customer-facing
  reference is useful. Normal Write welcome copy describes the current
  `letter` instead of promoting draft/autosave recovery before there is a real
  resume/discard workflow; a support/debug surface for exact IDs remains future
  work.
- Navigation/keymap direction: use `docs/tui-navigation-keymap-contract.md` as
  the source of truth before adding more TUI keybindings. The accepted model is
  fewer global controls, explicit focus states, `tab` for Write progression,
  `enter` for visible activation or multiline newlines, and `ctrl+s` for save
  only. The first
  implementation slice added a shared TUI action model used by both key
  dispatch and footer rendering. The next slice added explicit saved-recipient
  picker focus so `enter` applies a recipient only after intentional picker
  focus. The follow-up slice tightened
  Sender back navigation, removed `tab` as the letter-body preview command, and
  dropped the noisy payment-screen `enter close` footer action. Account-origin
  payment surfaces now use `esc account` and return to Account instead of
  Review. Write progression now advertises `tab` as the single forward key,
  `esc` as the back key, `enter` only for focused activation or multiline
  newlines, and `ctrl+s` only for save actions. Recipient compose uses
  right/left for the saved-recipient picker boundary. Sender compose now
  promotes the saved sender profile/return-address check inside `write /
  sender` when needed and keeps the Write breadcrumb focused on the current
  step. The planned Account navigation polish now uses one active Account focus
  at a time: menu selection, address-book list, recent-mail list, or one detail
  view. Account footers stay local and hide repeated global `w write` /
  `q quit` labels while preserving those shortcuts. Preview, review, and
  payment footers now follow the same rule for `q quit`: it remains a hidden
  non-editing shortcut, not local footer copy. The latest Write keymap cleanup
  removes hidden `ctrl+n`/`enter` progression aliases from ordinary compose
  fields, Preview, and Review; `tab` is now the forward Write key, `esc` is
  back, `enter` selects or inserts newlines, and `ctrl+s` saves.
- TUI palette direction: use the stamps.sh accent sparingly for orientation
  and focus. The primary accent is `#e5483e`; on light/paper surfaces use
  `#b7352d` when a darker tone is needed. In the terminal, reserve the accent
  for active top navigation, focused field/cursor indicators, selected menu or
  list rows, and the primary first-party payment link. Do not use it for
  success, warning, error, paid, checked, blocked, provider, payment, or
  fulfillment status, and do not use accent as decorative panel trim. TUI color
  now flows through semantic roles with explicit dark and light palettes; light
  terminals are a first-class target, so customer-facing labels, values, body
  copy, key hints, focused fields, borders, and status text must not rely on
  faint or near-white styling for readability. Theme selection supports
  `SNAILMAIL_TUI_THEME=auto|dark|light`, and manual QA/render proof lives in
  `docs/tui-theme-manual-qa.md`.
- TUI launch Write flow: normal progression is `sender -> recipient -> letter ->
  review -> payment`. Review is a compact order confirmation, not exact PDF
  preview. It shows sender/return, recipient/mailing address, resolved address
  state, page count, price, mail reference, and a short body excerpt only when
  it fits cleanly. Stripe Checkout owns exact Letter Preview for launch.
- TUI exact PDF preview direction: do not render PDFs/images in the terminal as
  the launch source of truth, and do not let the TUI construct storage/provider
  URLs. The behavior plan is preserved in
  `docs/tui-exact-pdf-preview-plan.md`, but the launch Payment screen does not
  show an exact PDF preview link or mailing-window/top-gap explanation.
- Write customer-copy polish: Sender profile copy now presents one saved sender
  profile for outgoing mail, with save/check actions separated: saving stores
  defaults, while checking verifies the return address. Review uses
  `address checked` for approved recipient addresses and is labeled as
  `write / review`; Payment is labeled as `write / payment`. Payment back-help
  now says where `esc` returns and that changes require a fresh payment link.
  Payment screens clear stale status when a new checkout starts and ignore
  refreshes for older payment attempts, so paid/mail copy only appears after the
  active payment is trusted as paid. Draft autosave remains invisible in normal
  Write footers until there is a visible recovery/discard workflow. Saved
  recipients show checked address state in the metadata line only, not as a
  duplicate inline suffix.
- Address validation: fake and Lob provider adapters, persisted snapshots,
  app-layer checkout/fulfillment gates, recipient TUI validation/approval,
  approved correction canonicalization, return-address account
  validation/approval, aggregate usage/cost observability, and saved-recipient
  validation reuse exist. Remaining product gaps are address autocomplete as a
  separate paid-product decision and broader live-send verification. Normal TUI
  copy should describe this as an address check and avoid exposing validation,
  approval, snapshot, or provider terminology on customer surfaces. The TUI now
  follows the minimal-keystroke Write flow documented in
  `docs/tui-address-validation-minimal-keystroke-plan.md`: `tab` from Sender
  and Recipient checks or reuses validation and continues when safe, material
  corrections stay in-place with `enter use suggested` while ordinary typing
  edits the focused field immediately, and Preview shows final selected address
  state instead of becoming the ordinary validation work screen. Blocked or
  provider-unavailable Sender/Recipient checks leave the address field focused
  and editable; retry, when available, uses `ctrl+r` so printable keys keep
  typing into the field. TUI reflects app-owned saved-recipient enrichment or
  safe standardization through `ContactService.AttachApprovedAddressValidation`
  and does not fall back to mutating saved recipients itself. `o keep original`
  remains hidden until the app layer exposes an explicit keep-original decision.
- Checkout/payment navigation: Checkout is not a true top-level tab. Payment is
  contextual to a completed draft, active payment attempt, or relevant Account
  order. Ambient `c checkout` behavior has been removed from the TUI nav and
  keymap. Account now prefers focused `p continue payment` / `p retry payment`
  actions only when the selected order can perform them. Paid orders, saved
  recipients, and the Account dashboard do not expose checkout/payment actions.
  Payment opened from Account returns to Account with the selected order focus
  intact.
- Payment retry: failed, canceled, and expired checkout attempts expose
  `p retry` in the checkout screen and `p retry payment` from relevant Account
  orders. The TUI calls the app retry boundary only; provider and storage
  details stay outside the terminal layer. Retry history is now grouped into an
  app read model over payment rows. The explicit order and payment-attempt
  schema foundation now dual-writes new checkout, retry, and webhook traffic,
  and historical backfill has a dry-run/apply admin path, but runtime reads
  still use the legacy grouping until the read-model flip is implemented.
- Checkout URL UX: the TUI now presents first-party short URLs backed by
  token-specific Stripe return URLs, uses optional OSC 52 copy and OSC 8
  hyperlink enhancements, and keeps provider URLs behind an explicit
  `R backup link` reveal. Normal copy should say backup payment link, not raw
  provider fallback.
- Final send UX: the checkout screen now reads fulfillment status through the
  app fulfillment read model and always shows a visible mail state for paid
  letters, including `mailing not started`. Payment, Account letters, and
  order detail all hide checkout links plus continue/retry payment actions after
  paid state, and paid-but-unqueued copy explains that mailing has not started
  and the user should contact support with the mail reference if it does not
  update. Queueing/submission controls and full receipt views remain
  future work. Payment screens use customer-facing payment labels and short
  `mail_...` references instead of raw stored payment IDs or provider status
  strings.
- Worker operations: `cmd/snailmail-worker` now has storage-backed leases,
  pre-claim provider config validation, retry scheduling for due pending
  submissions, retry exhaustion escalation, structured outcome logging,
  structured alert log delivery, optional routed webhook alert delivery, opt-in
  loop cadence/backoff, read-only provider inspection, and `cmd/snailmail-admin`
  recovery commands for reconciled `submission_unknown` and operator-reviewed
  `retry_exhausted` rows.
- Live-send safety hardening is recorded in
  `docs/fulfillment-live-send-safety-hardening-2026-06-01.md`: duplicate
  workers cannot double-submit the same leased row, one paid order cannot create
  multiple active Lob submissions, `submission_unknown` remains
  provider-reconciliation-first, and production Lob webhook/inspection posture
  is defined while live sends remain disabled.
- Exact-release fulfillment safety/admin preflight for integrated commit
  `f706dc8` on Fly staging release `v25` is recorded in
  `docs/fulfillment-live-send-preflight-f706dc8-v25-2026-06-01.md`: the target
  release contains the safety hardening, exact-commit checks passed, Lob
  test-mode verification passed, routed alert smoke delivered, admin
  list/detail/inspect-provider checks ran against staging, no attention-state
  fulfillment rows existed, the existing Lob test-mode row was inspectable, and
  live sends/worker loop remained disabled.
- Support-safe pre-provider cancellation is available through
  `snailmail-admin fulfillment submissions cancel-before-submission` and
  documented in `docs/fulfillment-support-cancel-before-submission.md`: it
  accepts one internal order or submission id, defaults to dry-run, requires
  `--apply --confirm-pre-provider-cancel`, refuses leased/provider-submitted/
  accepted/unknown rows, writes a local cancelled fulfillment/letter state with
  redacted output only, and does not touch worker loop or live-send guards.
- Staging acceptance for the support-safe pre-provider cancellation command is
  recorded in
  `docs/fulfillment-support-cancel-staging-acceptance-2026-06-02.md`: Fly
  release `v29` includes the command, dry-run is default, explicit apply against
  the existing submitted/provider-backed Lob test row is refused with no state
  mutation, output avoids raw provider/payment/address/body data, and no
  cancellation was applied because no owner-approved pending target was
  provided.
- Lob verification: `cmd/snailmail-admin fulfillment lob verify-test-submit`
  can create a synthetic Lob test-mode letter with a `test_...` key while
  rejecting live keys and avoiding storage/worker queues.
- Fulfillment preflight: staging Stripe webhook paid-state is proven and is now
  the prerequisite for the Lob test-mode paid-order preflight runbook in
  `docs/fulfillment-lob-test-paid-order-preflight-runbook-2026-05-31.md`.
  `snailmail-admin fulfillment queue paid-order` can dry-run or create exactly
  one pending Lob test-mode submission for one explicit paid, validated order,
  with fulfillment, live sends, and worker loop required to remain disabled.
  `snailmail-admin payments orders detail` ties the paid order, paid attempt,
  rendered artifact, and pending Lob submission together without printing
  addresses, letter body, checkout URL, or raw provider ids; when run by
  `--order-id` before queueing it now reports the order/payment/artifact
  evidence and a single expected `fulfillment_submission_missing` readiness
  issue.
  `snailmail-admin fulfillment submissions submit-lob-test` submits only one
  explicit pending Lob submission with a `test_...` key, redacts the Lob
  provider id in operator evidence, and prints a redacted failure-phase report
  before returning nonzero if submission stops before Lob request construction
  or in a Lob response. The staging rerun recorded in
  `docs/fulfillment-lob-test-paid-order-submit-rerun-2026-06-01.md` succeeded
  on release `v19`: the existing pending Lob test-mode submission was
  submitted, provider inspection found a dashboard-visible Lob test-mode
  letter, and live sends remained disabled. The earlier fake-provider discovery
  records remain historical context; Lob test mode is the provider-real staging
  proof path before any live-send approval.
- Web Checkout staging proof on Fly release v16 confirmed fresh SSH/TUI Stripe
  Checkout payment, webhook convergence, branded `/pay/<token>/success`
  `no-store`, and post-paid `/pay/<token>` non-redirect behavior. The same
  proof stopped the Fulfillment handoff because the fresh paid
  `mail_orders` row did not carry an approved recipient validation snapshot.
  Root cause was SSH runtime checkout wiring: the TUI had address validation,
  but `CheckoutService`/Stripe coordinator did not. The follow-up fix wires the
  live SSH checkout service with `AddressValidationService`; Platform must
  deploy it and Web Checkout must create a new fresh paid order before handing
  Fulfillment an approved `mail_order_id` for Lob test-mode preflight.
- Web Checkout reran the fresh SSH/TUI Stripe proof after Lob validation was
  active. The final checkout evidence was captured on Fly release v18 with
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob`, Stripe hosted Checkout
  stamps.sh branding, signed `checkout.session.completed` convergence to paid,
  `/pay/<token>/success` and post-paid `/pay/<token>` returning `no-store`
  first-party paid pages, and zero payment-read parity mismatches.
  `order_de63af5c7f76bd89b0ff7821bccf143e` is the approved staging
  `mail_order_id` for Fulfillment's Lob test-mode paid-order preflight:
  recipient validation is approved with provider `lob`, return validation is
  approved, and the prior rejected order was not reused.
- Production checkout staging readiness passed on Fly release v26 for the
  corrected launch-simple target. The current code guards the Stripe Checkout
  contract with card-only Session params, Link display disabled per Checkout
  Session, `stamps.sh letter` customer copy, order-attempt-backed `/pay` state
  tests, and fulfillment queue idempotency beside non-paid retry/reopen
  attempts. The release v26 proof created a fresh SSH/TUI checkout, captured
  screenshot evidence showing Apple Pay and Card only, confirmed
  Link/Klarna/Bank/Amazon Pay clutter absent, completed Stripe test payment,
  converged TUI state to paid, returned `no-store` from
  `/pay/<token>/success` and post-paid `/pay/<token>`, avoided a post-paid
  Stripe redirect, and returned zero mismatches for both limited and full
  parity across 13 payment intents and 4 users. This is staging evidence only;
  production still requires an explicitly approved private production
  test-mode smoke before live-mode cutover. Product preference now leans toward
  item name `Letter`; release v26 still shows `stamps.sh letter`, which is
  simple and free of internal/provider copy.
- Web Checkout added a read-only support lookup for customer-visible
  `mail_...` references:
  `snailmail-admin payments orders support-lookup --mail-ref mail_XXXXX`.
  It can use optional contact email and approximate time filters, returns
  redacted candidates instead of guessing when the short reference is
  ambiguous, and prints payment/latest-attempt/checkout-session state, paid
  timestamps, page count/price, address-validation summary, fulfillment state,
  and support next-action flags. It intentionally does not print letter body,
  full addresses, checkout URLs, invite codes, raw Stripe or Lob IDs, provider
  URLs, card/bank data, database URLs, or secrets. It is an admin read model
  only: no `/pay` runtime behavior, payment read-model setting, apply path,
  fulfillment enablement, or mail submission changed.
- Staging acceptance for the support lookup was captured in
  `docs/staging-support-mail-reference-lookup-proof-2026-06-02.md` on Fly
  release `v29`. The proof used existing staging reference `mail_1C40B` and
  showed found lookup, approximate-time filtering, receipt-filtered no-result,
  plain no-result, payment/latest-attempt state, submitted fulfillment state,
  address support summaries, and next-action flags. Existing staging data did
  not expose an ambiguous `mail_...` through read-only operator surfaces, so
  ambiguous behavior remains covered by the committed admin command test.
- Web Checkout added the first-party exact PDF preview surface:
  `/pay/{token}/preview`. The route reuses the existing short-lived checkout
  token, validates that the persisted PDF artifact matches the payment intent's
  user, letter, artifact, hash, and page-count boundary, and serves the exact
  artifact bytes with `Cache-Control: no-store`, no-index, no-referrer, and
  `nosniff` headers. Current launch TUI does not show the preview URL on Payment;
  the terminal stays a compact review/payment surface while Stripe Checkout owns
  Letter Preview. Stripe Checkout Session creation, webhooks, payment read-model
  settings, `/pay/{token}` redirect behavior, fulfillment, migrations, and apply
  paths were not changed.
- The first Lob test-mode paid-order preflight record is
  `docs/fulfillment-lob-test-paid-order-preflight-record-2026-05-31.md`:
  queueing one explicit paid order succeeded, but explicit Lob submit returned
  `invalid argument`; provider inspection by metadata found no Lob letter, so
  dashboard-visible provider evidence is not complete.
- Platform enabled real Lob test-mode fulfillment runtime for Fly staging on
  release `v39` and recorded
  `docs/staging-lob-test-fulfillment-runtime-2026-06-03.md`. Staging now runs
  `SNAILMAIL_FULFILLMENT_PROVIDER=lob`,
  `SNAILMAIL_FULFILLMENT_ENABLED=true`,
  `SNAILMAIL_FULFILLMENT_WORKER_LOOP=true`, Lob key mode `test`, and live
  sends `false`, with a new `worker` process group owned by
  `staging-lob-worker`. The worker started cleanly and repeatedly reported
  `claimed=0 submitted=0` with no pending/problem submissions matched.
  Redacted support lookup still exposes fulfillment/provider state. Fresh
  paid-order auto-submit is not yet proven because the current Stripe webhook
  path advances paid letters to `payment_authorized` but does not create a
  fulfillment submission; the worker can only submit pending rows created by
  the explicit queue boundary or a future app-owned auto-queue slice.
- Platform deployed integrated `main` commit `a6de8b9` to Fly staging release
  `v40` and recorded
  `docs/staging-main-a6de8b9-auto-lob-deploy-2026-06-03.md`. This release
  includes the paid-webhook-to-fulfillment-queue boundary, Lob test-mode worker
  submission path, staging Lob fulfillment runtime config, finalized launch
  Write flow, and Stripe-owned Letter Preview. API/SSHD/worker Machines were
  healthy, runtime posture remained Stripe test, Lob test, fulfillment provider
  `lob`, fulfillment enabled, worker loop enabled, and live sends disabled.
  Worker logs showed clean zero-claim outcomes with empty error fields.
  Platform then created and deployed `snailmail-staging-log-shipper` under org
  slug `stamps-sh` using `deploy/fly/staging-log-shipper/fly.toml`, subject
  filter `logs.snailmail-staging.>`, a Fly readonly org token, and the
  owner-provided Better Stack source/ingesting host as Fly secrets on the
  Log Shipper app only. Vector reported the `better-stack` sink configured and
  healthchecks passing, and fresh redacted API/SSHD/worker log events were
  generated after the shipper started. Better Stack searchable query proof still
  requires owner dashboard access or Query API credentials; the source token is
  ingestion-only and should be rotated after proof.
- Live sends: not approved. The readiness checklist requires address
  validation cost/usage observability, exact-release preflight, Lob test-mode
  paid-order preflight, alert routing or an explicit operational exception,
  and explicit principal/product approval before live Lob mail can be submitted.
- Address parsing: Lob address splitting is intentionally temporary and should
  be replaced by a dedicated address validation/correction slice.
- Address validation UX correction: `docs/address-validation-minimal-keystroke-ux-redesign.md`
  supersedes the preview-centered, manually checked/approved validation flow as
  the next product direction. Normal valid addresses should not require extra
  validation keystrokes; `tab` from Sender/Recipient should check or reuse
  validation once, advance automatically when no user decision is required, and
  preserve user choice for provider-classified safe standardization. Preview
  should be an approval surface, not the normal place to discover
  address-validation work.

## Next Slice

Continue with the worktree operating model: one physical worktree per
workstream, this repository path as the principal/integration worktree, and
explicit handoffs before merging. The current objective is not another feature
wave; it is closing the production trust gaps before public launch.

Current downstream role split:

- Web Checkout Bridge Engineer: owns `/pay/{token}`, Stripe checkout
  presentation, order-attempt payment reads, retry behavior, return pages, and
  production checkout proof.
- Fulfillment Platform Engineer: owns queue/submission idempotency, worker
  lease/retry safety, `submission_unknown` recovery, Lob test/live preflight,
  and provider inspection/admin evidence.
- Address & Deliverability Engineer: owns structured-address validation,
  provider evidence, approval/reuse semantics, usage/cost evidence, and the
  real Postgres contract when an approved test target exists.
- TUI/UX Engineer: owns terminal composition, structured address entry,
  reconnect/payment-resume UX, default terminal sizing, and app-service-backed
  status surfaces.
- Platform Engineer: owns staging/production Fly topology, deploy evidence,
  DNS/certs, backups/restore drills, log export, uptime checks, provider
  webhook configuration, and secret posture.
- Public Web Engineer: owns final public-site copy and route-safe public
  pages, not checkout/payment/fulfillment truth.
- Launch Operations / Trust and Policy is a needed non-feature ownership lane:
  support mailbox/workflow, refund/cancel policy, abuse/high-risk-mail policy,
  privacy/terms, retention/deletion posture, incident runbooks, and owner
  dashboard access.
- Future work must use separate branches and worktrees: see
  `docs/worktree-operating-model.md`.

- Add worker loop cadence and alert delivery integration before always-on
  fulfillment deployment.
- Keep checkout orchestration focused on the bridge and retry attempt model;
  account/receipt history can consume the checkout attempt read model later
  without expanding `/pay/{token}` into a full website.
- Backfill historical legacy payment rows and then flip payment status,
  checkout-link, account, and fulfillment reads to the explicit
  order/payment-attempt model before hardening account/receipt history.
- Keep extending TUI final-send/status surfaces through app read models only;
  do not add storage or provider calls to the TUI.
- Preserve the address-validation cost contract while redesigning the UX:
  automatic checks on Sender/Recipient progression are acceptable only with
  exact fingerprint reuse, in-flight dedupe, snapshot-backed persistence, and
  usage observability. Do not add passive render/preview/autosave/reconnect
  provider calls or autocomplete without product approval.
- Lob address-verification test keys are integration fixtures, not real
  arbitrary-address deliverability checks. Staging may use documented Lob test
  fixture inputs such as `deliverable`, `missing unit`, or
  `undeliverable block match` to exercise branches, but arbitrary real-address
  QA requires live address-verification credentials and cost/usage guardrails.
- Continue saved-contact UX hardening with edit/delete/merge once the app
  contracts exist.
- Keep using persisted artifact IDs and hashes as the payment/fulfillment
  boundary.
- Keep Postgres `BYTEA` artifact storage for local/low-volume launch; revisit
  encrypted object storage before broader paid scale.
- Drop mailed invite creation/fulfillment from the MVP roadmap. Keep existing
  access-code support only as an optional local/operator control.
- Add account recovery/re-linking for revoked or rotated SSH keys.
- Add visible draft recovery and discard controls before making autosave more
  prominent again; until then, normal TUI surfaces keep draft saves quiet.
- Keep the TUI calling app services; do not let it talk directly to storage.
- Do not add professional-platform features such as bulk sends, CRM/accounting
  integrations, team reporting, or WYSIWYG document design before launch. This
  product should win by being a delightful terminal-native one-off send, not by
  pretending to replace professional mailing workflows.
