# Snail Mail Product And Architecture Direction

This document captures the product thesis, audience, experience bar, current
prototype assessment, and production architecture direction for an SSH TUI that
sends real letters through USPS-compatible fulfillment.

## 1. Product Thesis

Snail Mail should make sending a physical letter feel like shipping a tiny piece
of real-world infrastructure.

The magic is not "a form in a terminal." The magic is that a user can open an
SSH session, write something meaningful, see the exact physical artifact, pay,
and confidently send real mail without leaving the keyboard. The terminal is the
stage, but the product is trust.

Working positioning:

> Real mail, sent like code.

The experience should feel:

- Fast: no signup wall before the user understands the magic.
- Precise: every page, address, cost, and state transition is visible.
- Cool: it feels like an operator console for the physical world.
- Human: the result is a real artifact, not another notification.
- Serious: users trust it with addresses, payment, and private words.

The product should be delightful because it is competent. Terminal users forgive
rough edges in internal tools. They do not forgive rough edges in tools that
take money, store private content, and mail physical documents.

## 2. Audience

The first audience is not "everyone who sends mail" or "everyone who needs to
send professional mail." It is people who already feel identity and agency
inside terminals:

- Developers who enjoy high-quality CLI/TUI products.
- Founders, builders, and indie hackers who like novel distribution surfaces.
- Technical operators who prefer keyboard-native workflows.
- People who love using software that makes the internet feel weird and alive.

The product sells because it gives these users three feelings at once:

1. Power: "I can command the postal system from SSH."
2. Taste: "This is beautifully made, not a gimmick."
3. Proof: "A real thing happened in the real world."

The novelty earns the first session. Reliability earns the second.

### Business Scope Decision

Treat this as a novelty-first microbusiness unless real post-launch demand
proves otherwise.

The SSH interface is the product's charm and its market constraint. Professional
mail senders who live in Salesforce, QuickBooks, CRMs, marketing suites, legal
workflows, or existing Lob/PostGrid-style tooling do not need an SSH-only mail
tool. Trying to win those workflows would push the product toward templates,
bulk sends, WYSIWYG editing, uploads, CRM/accounting integrations, team
permissions, reporting, and compliance features that are already better served
elsewhere.

For launch, the honest target is a delightful one-off send: a developer or
terminal fan finds the product, smiles, sends a real letter, maybe shares the
experience, and may or may not return. Build for that loop. Keep the operating
cost low, the irreversible path safe, and the experience memorable.

Do not pursue professional mail-platform features before launch:

- bulk or mass-send workflows;
- CRM, accounting, marketing, or sales integrations;
- enterprise/team permissions and reporting;
- WYSIWYG document design;
- generic mail automation APIs as the primary product.

Small scripting, templates, or API affordances can be reconsidered only after
launch if users pull the product there. They should remain extensions of the
terminal novelty, not a pivot into competing with professional mailing tools.

## 3. Experience Principles

### Make The First Send Cinematic, Not Cute

The first session should be short, confident, and memorable:

```text
$ ssh mail.example.com

snail-mail
real mail, sent like code

> compose
```

The user should never feel dumped into a questionnaire. They should feel like
they entered a precise tool.

### Keep The TUI Native

Great TUIs are not web apps squeezed into monospace. They are keyboard-first,
stateful, dense, and readable.

Core interaction ideals:

- Command palette for jumping: `compose`, `contacts`, `drafts`, `sent`,
  `status`, `help`.
- Fuzzy contact search.
- One-key navigation, visible but unobtrusive.
- Draft autosave on every meaningful edit.
- Explicit review before irreversible actions.
- Vim-style and non-Vim-friendly shortcuts where possible.
- Terminal-safe copy: receipts and status lines that are useful in logs or chat.

### Borrow From Terminal-Native Commerce

The strongest reference pattern from `terminal.shop` is not its exact visual
skin. It is the way the TUI behaves like a durable application:

- A top-level tab bar makes the terminal feel like a place, not a survey.
- Account, checkout, and primary-workflow surfaces are always visible.
- Forms use sparse labels, prompt markers, generous spacing, and direct
  keyboard flow instead of stacked web-form chrome.
- Checkout is staged with breadcrumbs: shipping / payment / confirmation.
- Saved account state matters: addresses, order history, payment state, and
  identity are surfaces the user can return to.
- Footer shortcuts make the app self-teaching without long instructions.
- The UI keeps the novelty, but the persistence makes it trustworthy.

For snail-mail, the equivalent shape should be:

- `w write`: compose, recipient, preview, review, payment, receipt.
- `a account`: mail history, saved addresses, SSH keys, access, settings.
- `c checkout`: current letter, price, payment URL/status, confirmation.
- Future command palette: jump quickly without forcing a linear wizard.

This does not mean terminal card entry should be our default. Hosted Stripe
Checkout is the right launch path because it preserves trust and keeps card data
out of SSH while still letting the TUI own the product experience around it.

### Make Physicality Visible

The preview must not be a text echo. It should show the artifact:

- Page count.
- Paper size.
- Margins.
- Address block position.
- Return address.
- Single-sided vs double-sided.
- Black-and-white vs color.
- Provider/USPS service level.
- Price and estimated delivery window.

The user is not just approving text. They are approving a physical output.

### Create Shareable Delight Without Leaking Privacy

The product should create moments people want to share, but never by exposing
private content or recipient details.

Good share artifacts:

- Redacted receipt.
- Letter status timeline.
- "Sent from SSH" badge.
- A short, copyable send log with content hashes and no PII.

Bad share artifacts:

- Screenshots that reveal addresses.
- Logs with letter content.
- Receipts with full recipient data.

## 4. Desired Core Flow

```text
connect -> identify -> compose -> recipient -> render -> price -> pay -> send
        -> track -> receipt/archive
```

For public launch, the happy path should feel like:

1. User connects over SSH.
2. App recognizes SSH key or offers a short account bootstrap.
3. User composes text or pastes Markdown.
4. User chooses or enters recipient and return address.
5. App validates and normalizes addresses.
6. App renders a deterministic print PDF and terminal preview.
7. App shows page count, cost, service, and delivery estimate.
8. User pays or selects saved billing.
9. User confirms with an explicit send action.
10. Background job submits to fulfillment.
11. User gets a stable mail ID and status timeline.

The first send should be achievable in under two minutes when payment is already
available, and under five minutes when onboarding is required.

## 5. Current Architecture

The prototype is intentionally small:

- `main.go` starts a Wish SSH server.
- `internal/tui/model.go` owns the entire Bubble Tea user flow.
- `internal/domain` defines the first letter, address, and lifecycle state
  primitives.
- `internal/app` owns the first compose preview use case consumed by the TUI.
- `internal/storage` defines the persistence boundary, with an in-memory
  implementation for tests and local composition.
- `internal/storage/postgres` contains the first durable storage adapter, backed
  by the initial migrations in `migrations/`.
- The local server accepts SSH public-key auth, derives the key's SHA256
  fingerprint, auto-enrolls a volatile in-memory user, and autosaves drafts
  through the app/storage boundary.
- Runtime storage is configurable with `SNAILMAIL_STORAGE=memory|postgres`; a
  configured database URL selects Postgres automatically.
- Optional local/operator access gating can be enabled with `SNAILMAIL_REQUIRE_INVITE=true`.
  Comma-separated `SNAILMAIL_INVITE_CODES` are bootstrapped into storage as
  one-time access records. Unknown SSH keys must connect with an unclaimed
  access code as the SSH username, while known keys can reconnect. This is not
  the launch or growth model.
- A reusable storage contract suite defines expected storage behavior; memory
  runs it by default, and Postgres runs it when `SNAILMAIL_TEST_DATABASE_URL` is
  configured.
- `internal/render` now produces deterministic text layout and PDF render
  artifacts consumed by the app/TUI preview.
- Rendered artifacts can be stored immutably through the storage boundary,
  including PDF bytes, preview lines, content hash, page count, and byte count.
- `app.RenderService` renders a saved letter into a persisted artifact so
  payment and fulfillment can later depend on stored artifact IDs and hashes.
- The TUI is a paged wizard: welcome, from, to, address, body, preview, sent.
- There is durable storage, optional access-code-gated SSH identity, draft autosave,
  deterministic artifact persistence, payment/fulfillment foundations, and an
  address-validation provider boundary with app-layer payment/fulfillment
  gates plus a recipient validation approval flow in the SSH preview. The
  accepted correction direction is implemented for recipients: approved
  normalized addresses become canonical render/payment/fulfillment input.
  Account return addresses now have the same explicit validation, approval, and
  canonicalization boundary. Aggregate validation usage/cost observability is
  available through the admin command, and saved recipients can reuse approved
  checked-address metadata without background provider calls. The pilot cost
  posture now records the Lob unit-cost source/date and stop thresholds. The
  remaining production gaps are broader end-to-end hardening and launch
  approval.

This is a useful proof of concept. It is not yet an application architecture.
Right now the TUI is the product, the domain layer, and the workflow engine all
at once. That is fine for a demo and dangerous for production.

## 6. Current Gaps, Bugs, And Flaws

### Product And UX Gaps

- The app does not yet communicate premium trust. The current copy says
  "prototype" and "stub", which is honest for development but not the target
  emotional texture.
- The flow now has an account-level return address model, but return-mail
  handling policy and support operations still need launch decisions.
- The preview is generated from the render artifact, but it is not yet a full
  small-terminal overflow experience.
- Address input now uses structured USPS/Lob fields as the primary app/TUI
  boundary. The remaining address risk is launch evidence: a fresh release
  candidate must prove both recipient and return-address validation use Lob
  evidence through structured fields and do not fall back to free-text parsing
  or fake-provider leftovers.
- Contacts, saved recipients, account return addresses, drafts, order/payment
  attempts, and fulfillment submissions now exist. Public-launch support still
  needs a trustworthy "what happened to this letter?" operator path, visible
  lifecycle/timeline language, and support policy.
- Receipt email is captured on mail orders and sender profiles, but receipt
  delivery and user-visible receipt policy are not yet a complete product
  promise.
- There is no recovery path for disconnects, terminal resize issues, accidental
  exits, or abandoned payment.

### Bugs Found During Initial Assessment

Resolved so far:

- `q` no longer quits globally while typing in text inputs or textareas.
- Status text is derived from the current step before render, so the footer no
  longer displays one frame stale.
- The sent screen now exits on Enter, matching its own copy.
- `View` no longer mutates model state.
- The unused stored SSH session was removed from the TUI model; the session is
  still used to create the terminal renderer.
- Preview now shows required missing fields, and the stub send action will not
  advance while required fields are missing.
- SSH sessions now receive an app-level identity when a public key is presented.
- Draft edits autosave through `app.DraftService` instead of directly from the
  TUI to storage.
- Preview now shows a price quote, and `ctrl+s` moves through an explicit review
  step before creating a provider payment intent.
- Identified sessions now persist payment intents with checkout idempotency keys
  and references to saved letters/rendered artifacts.
- A real Stripe hosted Checkout provider and Stripe webhook API entrypoint now
  exist behind the payment boundary.

Still open:

- The TUI now shows first-party checkout links and paid states, but it still
  needs launch-grade reconnect, resume, abandoned-payment, and small-terminal
  QA evidence.
- The body preview now budgets lines for short terminals, but it is not a full
  scrollable viewport.
- Identity now has durable storage primitives and optional access-code enforcement,
  but account linking, key rotation, revocation UI, and user-visible recovery
  are still future work.

### Production Gaps

- User and SSH identity domain/storage primitives exist, and the local SSH flow
  can enforce one-time access codes when operators need it. There is no account
  linking, key rotation, or recovery UI yet.
- Storage interfaces, in-memory storage, and configurable Postgres storage now
  exist. Production backup/restore and migration ownership are planned, but
  production restore evidence has not been recorded.
- Lifecycle state transitions exist in the domain package, but are not yet
  persisted or enforced across workers/jobs.
- Fulfillment submission storage, worker leasing, retry fields, and admin
  inspection exist. Live launch still needs exact-release proof that duplicate
  submissions cannot be created, `submission_unknown` is recovery-first, and
  the first live worker pass is one-shot and operator-watched.
- Rendered artifact storage exists in memory/Postgres, but production object
  storage, encryption, retention, and artifact deletion policy are not designed
  yet. The current deterministic PDF renderer is intentionally small and still
  needs provider-readiness checks before it can be treated as fulfillment-grade.
- Lob test-mode fulfillment has been proven with a dashboard-visible test
  letter. Live fulfillment is still blocked on production Lob account/webhook
  review, exact-release live-send preflight, central log retention, and
  explicit principal/product approval.
- Pricing, fake payment, Stripe hosted Checkout creation, Stripe PaymentIntent
  creation primitives, and Stripe webhook ingestion exist. Payment completion
  reconciliation UX is not polished yet.
- Payment creation has idempotency keys; final send still needs idempotency.
- No encryption strategy for addresses, letter bodies, or rendered artifacts.
- No finalized retention/deletion policy.
- No finalized public abuse, spam, high-risk-mail, or account-hold policy.
- No audit log for sensitive operations.
- Staging run records and admin commands exist, but production log export,
  uptime checks, owner dashboards, and launch incident surfaces are not yet in
  place.
- Focused TUI, app, domain, storage, Postgres contract, render, fake payment,
  Stripe provider, and webhook endpoint tests exist; no fulfillment, worker, or
  full end-to-end provider tests yet.

## 7. Principal Architecture Direction

Keep Go, Wish, Bubble Tea, and Lip Gloss. They are the right primitives for this
product. The mistake would be letting the TUI remain the place where business
truth lives.

The production direction should be a modular monolith first, not microservices.
This product has many correctness boundaries, but a small team benefits from one
deployable unit until scale proves otherwise.

Recommended shape:

```text
cmd/
  snailmail-sshd/          SSH entrypoint
  snailmail-worker/        background jobs
  snailmail-api/           webhooks, admin, optional web account flows

internal/
  tui/                     Bubble Tea screens and input handling
  app/                     application services and use cases
  domain/                  users, contacts, letters, payments, lifecycle
  render/                  text/Markdown/PDF to canonical print artifact
  address/                 validation, normalization, deliverability
  payments/                Stripe adapter behind an interface
  fulfillment/             Lob/PostGrid/provider adapter behind an interface
  storage/                 encrypted artifacts and metadata storage
  jobs/                    queue definitions and retry policy
  auth/                    SSH key identity, sessions, account bootstrap
  observability/           logging, metrics, tracing helpers
```

Critical rule:

> The TUI must call application services. It must not directly call Stripe, a
> mail provider, object storage, or the database.

That keeps the product testable, makes future web/API surfaces possible, and
prevents UI state from becoming business state.

## 8. Domain Model

Start with explicit domain objects:

- User: account, billing state, policy flags.
- SSHIdentity: public key fingerprint, user ID, last seen, revoked state.
- Contact: name, normalized address, deliverability metadata.
- Draft: user ID, body source, recipient candidate, autosave version.
- Letter: canonical record of an intended physical mailing.
- RenderedArtifact: immutable PDF, preview data, page count, content hash.
- PaymentIntent: provider IDs, amount, currency, status, idempotency key.
- FulfillmentJob: provider request/response, retries, external IDs.
- MailEvent: append-only lifecycle events.

The letter lifecycle should be a real state machine:

```text
draft
validating_address
address_validated
rendering
rendered
pricing
priced
payment_required
payment_authorized
queued
submitted_to_provider
accepted_by_provider
mailed
failed
cancelled
refunded
```

State transitions should be validated in code and recorded as events. Avoid
scattered booleans like `paid`, `sent`, `submitted`, and `failed`.

## 9. Rendering Direction

Rendering is the heart of trust.

Production rules:

- The artifact the user approves must be the artifact sent to fulfillment.
- The renderer must produce an immutable PDF before payment capture or final
  send.
- The renderer must return page count, dimensions, margins, content hash, and
  preview data.
- The TUI preview can be terminal-native, but it must be derived from the same
  canonical artifact metadata.
- PDFs and rich uploads must be sanitized and constrained.
- Rendering should run in a sandboxed process or hardened worker.

For v1, prefer a narrow input surface:

- Plain text.
- Markdown subset.
- Optional PDF upload only after the core letter path is reliable.

Do not accept arbitrary HTML rendering from users in the first production
version unless the renderer is strongly sandboxed and heavily tested.

## 10. Payments Direction

Payment should be explicit and boring.

Recommended approach:

- Use Stripe behind a local `payments.Provider` interface.
- Create payment intents server-side with stable idempotency keys.
- Use hosted web checkout for first-time card entry, but present it through a
  first-party short URL instead of showing raw Stripe URLs in the TUI.
- Save reusable billing only through Stripe-supported mechanisms.
- Listen to webhooks in `snailmail-api`.
- Do not mark a letter sendable until the payment state is confirmed by trusted
  server-side state.
- Capture only when the artifact and price are final.

The TUI should show payment state, not own payment truth.

See `docs/web-checkout-bridge-architecture.md` for the target short checkout
URL, route, token, and website growth architecture.

## 11. Fulfillment Direction

Use a fulfillment provider abstraction from day one. The likely launch path is a
print-and-mail API provider rather than trying to directly become a mail
operations company.

The abstraction should support:

- Address validation and normalization when the provider offers it.
- Letter creation/submission.
- Cancellation when provider state allows it.
- Provider status webhook ingestion.
- Cost estimates.
- Provider request/response audit storage with PII redaction in logs.
- Sandbox mode and fake provider for tests.

Vendor selection criteria:

- Deliverability and USPS integration quality.
- Deterministic PDF handling.
- Address validation quality.
- Webhook reliability.
- Cancellation/refund support.
- Data retention and privacy posture.
- Support responsiveness.
- Unit economics at low and moderate volume.

Do not bake provider language into the domain model. The user is sending a
letter; the provider is an implementation detail.

See `docs/lob-fulfillment-slice-plan.md` for the next fulfillment slice and
`docs/agent-welcome-and-role-handoff.md` for the downstream role split.

## 12. Security And Privacy Direction

This product handles private writing, physical addresses, and money. Treat it as
sensitive from the first paid test.

Baseline requirements:

- SSH key based identity with revocation.
- Account bootstrap flow that does not rely on trusting arbitrary SSH usernames.
- Rate limits per IP, account, and key fingerprint.
- Idle session timeout.
- Encrypted storage for letter bodies, addresses, and rendered artifacts.
- Strict log redaction. Never log full letter bodies or full addresses.
- Secret management outside `.env` in production.
- Separate access paths for production support/admin work.
- Append-only audit events for send, cancel, payment, address changes, and
  fulfillment submission.
- Retention controls: user-visible deletion plus internal expiry policies.
- Abuse policy for spam, harassment, illegal content, and high-risk mailings.

Useful privacy posture:

> We keep the minimum data needed to send, support, and prove the mailing. You
> choose what gets archived.

## 13. TUI Information Architecture

The production TUI should graduate from a linear wizard to an operator console:

```text
+----------------+----------------+----------------+----------------+
|   snail-mail   |    w write     |   a account    | c checkout [1] |
+----------------+----------------+----------------+----------------+
write / recipient / letter / preview / payment

Draft: thank-you-note                 status: autosaved 14:32:08
----------------------------------------------------------------
To:        Grace Hopper
Address:   approved mailing address
Service:   First-Class compatible
Pages:     2
Total:     $x.xx

[ editor / preview / review panel ]

----------------------------------------------------------------
ctrl+p command palette   ctrl+s save   ctrl+r review   esc back
```

Important screens:

- Write home: recent drafts, recent sends, quick compose.
- Compose: body editor and metadata side panel.
- Recipient: contact search, address validation, suggested corrections.
- Preview: page/page-break view and physical metadata.
- Review: deploy-style confirmation.
- Checkout: current letter, price, payment URL/status, confirmation.
- Sent: timeline, receipt, copyable mail ID.
- Account: order history, saved addresses, SSH keys, access, payment state,
  receipts, limits.
- Help: compact, terminal-native command reference.

Current implementation note:

- The live TUI intentionally remains on the last stable compose wizard. A first
  app-shell spike was rolled back because it degraded layout and keyboard
  behavior.
- Saved contacts now have domain, app-service, memory, and Postgres foundations.
  The next UI attempt should wire account/address selection into that service
  only after the layout is designed and regression-tested.
- Recipient address validation now runs through app read models in preview:
  users can validate, review normalized suggestions, approve a snapshot, and
  only then proceed to payment review. The TUI does not call providers or parse
  provider response payloads.
- Approved normalized recipient-address corrections become the canonical
  mailed/rendered address. Approval updates the draft before payment review, and
  checkout/fulfillment gates compare against that canonical address.
- Account return-address approval now stores the approved canonical
  provider-normalized address on the account row, and fulfillment exact-checks
  that validation ID before provider submission.

## 14. Testing Strategy

Correctness must be designed into the system, not inspected afterward.

Minimum serious test suite:

- Unit tests for state transitions.
- Unit tests for price calculation inputs and invariants.
- Unit tests for address validation result handling.
- Golden tests for rendering from text/Markdown to artifact metadata.
- TUI update tests for key handling, focus, navigation, and validation gates.
- Snapshot tests for important TUI screens at common terminal sizes.
- Integration tests with fake Stripe and fake fulfillment adapters.
- End-to-end SSH tests for first send, reconnect, cancel, and failure recovery.
- Idempotency tests for duplicate send keypresses, webhook retries, worker
  retries, and SSH reconnects.

Production readiness checks:

- Runbook for pausing fulfillment.
- Runbook for refunding and cancelling.
- Observability dashboard for queue lag, provider failures, payment failures,
  render failures, and send volume.
- Alerting on failed state transitions and provider webhook drift.

## 15. Suggested Build Plan

### Slice 0: Stabilize The Prototype

- Completed: fix global `q` behavior so normal typing works.
- Completed: make `View` pure and derive status before rendering the footer.
- Completed: make Enter on the sent screen actually close.
- Completed: add basic TUI update tests.
- Completed: keep README/go.mod Go version requirements aligned.
- Remaining: address preview overflow, field-level correction UX, and
  broader launch hardening before any paid flow feels production-ready.

### Slice 1: Add A Domain Core

- Completed: introduce `domain.Letter`, `domain.Address`, `domain.LetterState`.
- Completed: add validated state transitions.
- Completed: move preview data out of the Bubble Tea model and into
  application services.
- Completed: add unit tests for domain, app, and TUI integration behavior.
- Remaining: lifecycle is not yet persisted or connected to background work.

### Slice 2: Persistence And Identity

- Completed: add user and SSH identity domain primitives.
- Completed: add draft, letter, and mail event storage interfaces.
- Completed: add in-memory storage for users, SSH identities, drafts, letters,
  and events.
- Completed: add storage tests covering identity lookup/revocation, draft
  updates, letter events, and cross-user overwrite protection.
- Completed: wire SSH public-key fingerprints into app-level identity lookup.
- Completed: add draft autosave through the app/storage boundary.
- Completed: add initial durable Postgres schema and storage implementation.
- Completed: wire configurable runtime storage with optional Postgres
  migrations.
- Completed: add initial durable access-code records and one-time claiming for
  unknown SSH keys.
- Completed: add local Postgres smoke-test scaffold and shared storage contract
  tests.
- Completed: run the Postgres smoke test against local Docker Postgres.
- Remaining: add account bootstrap, account linking, and key recovery in the
  live SSH flow. Do not build mailed invites as an MVP dependency.

### Slice 3: Rendering

- Completed: add deterministic plain-text layout metadata and page preview.
- Completed: add deterministic PDF artifact bytes.
- Completed: generate TUI preview from artifact metadata.
- Completed: add immutable rendered artifact storage in memory and Postgres.
- Completed: add an app render service that persists a rendered PDF artifact.
- Completed: add TUI page navigation for multi-page rendered previews.
- Completed: add Markdown/plain-text input rules with unsupported-format
  fallback.
- Completed: add golden tests for stable render outputs and artifact metadata.
- Completed: add small-terminal preview line budgeting.
- Deferred: keep Postgres `BYTEA` artifact storage for local/low-volume launch;
  revisit encrypted object storage before broader paid scale.

### Slice 4: Pricing, Payment, And Review

- Completed: add pricing primitives that quote from rendered artifact page
  count.
- Completed: add a payment provider boundary and deterministic fake provider.
- Completed: add checkout service that ties fake payment intents to artifact
  hashes.
- Completed: add explicit TUI review/confirm screen before fake payment intent
  creation.
- Completed: persist payment intents connected to saved letters and rendered
  artifacts.
- Completed: add checkout idempotency keys for persistent payment-intent
  creation.
- Completed: add persisted payment status updates and idempotent payment event
  ingestion.
- Completed: advance paid letters to `payment_authorized` from payment webhook
  events.
- Completed: add Stripe-shaped webhook decoding and signature verification
  boundary.
- Completed: add real Stripe test-mode PaymentIntent and hosted Checkout
  creation behind the provider interface.
- Completed: add `snailmail-api` with a signed Stripe webhook endpoint.
- Completed: show the hosted Checkout URL in the sent/payment screen.
- Remaining: add a waiting/polling payment status UX for terminal users.
- Remaining: add idempotency keys around final send.

### Slice 5: Fulfillment

- Add provider abstraction and fake provider.
- Integrate one real print/mail provider in sandbox mode.
- Add status webhook handling.
- Add cancellation/refund paths where supported.

### Slice 6: Public Launch Readiness

- Add rate limits and abuse controls.
- Add admin/support tooling.
- Add monitoring and runbooks.
- Launch publicly only after the irreversible path is trusted. Do not depend on
  invite gating or allowlists as product mechanics.

## 16. Product Bar For Public Launch

Do not charge real users until these are true:

- A user can reconnect and recover their draft.
- A user cannot accidentally send twice.
- A user cannot send without seeing final cost and physical preview.
- The approved artifact is immutable and traceable.
- Failed payment cannot submit fulfillment.
- Failed fulfillment cannot silently charge without a recovery path.
- Logs do not contain private letter content or full addresses.
- Support can answer "what happened to this letter?" from events.
- There is a clear refund/cancel policy.
- There is a kill switch to pause all fulfillment.

### Remaining Public Launch Gaps

As of 2026-06-01, the happy path has been proven in staging with real provider
test credentials, but public launch is still blocked by production trust and
operations work:

- Production environment: provision and prove the production Fly app, Managed
  Postgres cluster, DNS, HTTPS certificates, raw SSH/TCP ingress, production
  backups, and restore drill. Production must start behind invite/operator
  control until the private proof passes.
- Payment: decide the Stripe production launch mode, configure the matching
  webhook endpoint, keep hosted Checkout card data inside Stripe, and rerun the
  exact release candidate proof through first-party `/pay` routes with
  `Cache-Control: no-store`.
- Address validation: run a fresh release-candidate proof that structured
  recipient and return-address inputs produce Lob-backed approvals and that
  saved recipient/sender-profile reuse does not create duplicate provider
  calls.
- Fulfillment: complete exact-release live-send preflight, prove duplicate
  submission prevention, keep `submission_unknown` provider-reconciliation
  first, review Lob production account/webhooks/secrets, and record explicit
  approval before any real physical mail is submitted.
- Observability: export production logs to a central store, add HTTPS and SSH
  uptime checks, verify routed fulfillment/payment alerts, and make queue lag,
  provider failures, webhook failures, and payment failures inspectable by
  owners.
- Admin and support: support must be able to answer "what happened to this
  letter?" from redacted order/payment/artifact/fulfillment/admin evidence
  without exposing full letter content unnecessarily.
- Policy: finalize support mailbox, refund/cancel policy, abuse/high-risk mail
  policy, privacy/terms, and retention/deletion posture before broad access.
- Product surfaces: final public-site copy, payment-return pages, TUI reconnect
  and small-terminal behavior, and receipt-email semantics must not promise
  more than the system delivers.

### Launch Operations / Trust Checklist

Status as of 2026-06-01: not launch-approved. This is an operating checklist,
not legal advice and not live-send approval. Shared run records, support notes,
and docs must not include secrets, full addresses, letter bodies, checkout
tokens, invite codes, raw provider IDs, raw provider URLs, or raw provider
payloads.

Before private production proof:

- [ ] `support@stamps.sh` or the owner-approved support inbox exists, can
  receive mail, and has an owner/operator assigned for the proof window.
- [ ] Support intake copy asks only for the short `mail_...` reference when
  available, approximate checkout/send time, terminal-visible status text, and
  a redacted description.
- [ ] Operator can map a customer-facing `mail_...` reference to an internal
  order without asking for letter content, full addresses, checkout URLs, or
  provider IDs. Current gap: normal TUI surfaces show short references, but the
  admin/support lookup path is still internal-ID oriented.
- [ ] `snailmail-admin payments orders detail` works in the target environment
  and prints order/payment/artifact/fulfillment evidence without addresses,
  letter body, checkout URL, or raw provider IDs.
- [ ] Operators can list/detail fulfillment submissions and inspect provider
  state when the selected proof mode needs that provider.
- [ ] Private proof copy is mode-honest: if fulfillment is fake, test-mode, or
  live mail is disabled for a proof audience, the proof invitation and operator
  runbook say that clearly. Public marketing pages describe the production
  product and must not be repurposed as proof-mode disclosure.
- [ ] Owner can access Fly production app, production Managed Postgres backup
  controls, Stripe test-mode dashboard and webhook events, DNS, GitHub release
  evidence, and the support inbox.
- [ ] Backup capture and restore-drill expectations are understood before any
  irreversible proof data is created.

Before public launch:

- [ ] Public web Support, FAQ, Privacy, Terms, Pricing, and checkout return
  pages are reviewed for production launch truth, support readiness, and legal
  policy fit.
- [ ] Refund, cancellation, failed-mail, blocked-mail, and abuse policies are
  approved by the owner. Legal review required before treating Privacy or Terms
  as final public legal terms.
- [ ] Retention/deletion posture is approved. Legal review required for what
  may be deleted after payment, fulfillment submission, mailing, refund,
  dispute, abuse review, or legal hold.
- [ ] Support can answer "what happened to this letter?" from redacted order,
  payment, artifact, address-validation, fulfillment, webhook, and log
  evidence.
- [ ] Support has an owner-approved path for manually refunding in Stripe and
  recording the local support outcome until product-level refund state is
  implemented end to end.
- [ ] Support has an owner-approved path for stopping a paid letter before
  provider submission. If the provider has already accepted the mailpiece,
  cancellation must be described as best-effort only.
- [ ] Blocked mail categories are visible enough for support to explain the
  category without exposing sensitive content or raw provider details.
- [ ] Production logs are exported to the approved central sink with the
  approved retention period, and logs are sampled for redaction before launch.
- [ ] Uptime checks exist for HTTPS `/healthz` and SSH TCP `23234`.
- [ ] Owner access is verified for Fly, Stripe live mode, Lob live/test mode,
  DNS, GitHub, central logs, uptime monitoring, and support tooling.
- [ ] Incident ownership is explicit for payment webhook failures, checkout
  outages, fulfillment worker failures, provider webhook drift,
  `submission_unknown`, provider downtime, data exposure, and abuse reports.

Public web copy audit against `internal/web/public.go`:

- `/support`: launch-suitable if the support inbox exists. It correctly asks
  users not to include private letter content, full addresses, payment links,
  card numbers, or bank details. Current gap: support must be able to resolve
  the short mail reference before public launch.
- `/faq`: launch-suitable for the production product if live fulfillment is
  approved before public traffic. It should say paid letters are prepared,
  printed, and mailed because that is the product promise. Do not add
  staging-only, fake-provider, or private-proof caveats to public FAQ copy.
- `/privacy`: operationally conservative because it says records may be
  retained while needed and does not promise self-service deletion. Legal
  review required before public launch.
- `/terms`: not final legal terms. The payment/sending copy is only accurate
  for a public launch where live fulfillment is approved, which is the intended
  launch condition. The cancellation/refund paragraph uses "may" and does not
  promise an automated refund or cancel path, but the owner must approve the
  actual policy.

Minimum support workflow:

1. "Did my letter send?"

   Intake: ask for the `mail_...` reference if visible, approximate checkout or
   payment time, and the terminal-visible payment/mail status. Do not ask for
   full address, letter text, checkout URL, invite code, or provider URL.

   Operator path: find the order from support-safe lookup or, until that exists,
   through owner-only internal evidence; run `snailmail-admin payments orders
   detail` when an internal order ID is known; inspect fulfillment submissions
   and provider state if there is a provider submission. Reply with the highest
   trusted state: unpaid/open, paid but not queued, queued, submitted,
   accepted/mailed, failed, blocked, or unknown/reconciling. Do not claim postal
   delivery tracking unless a launch feature actually exposes it.

2. "Can I cancel?"

   Before payment: no mail has been sent; user can abandon or cancel Checkout.
   After payment but before fulfillment submission: support may be able to stop
   the order only if an owner-approved hold/cancel path exists for the exact
   launch mode. After provider submission: cancellation is best-effort and
   provider/state dependent. Owner/legal review required for the public promise
   and refund relationship.

3. "Can I get a refund?"

   Current implementation does not provide a complete in-product refund
   workflow. Launch support must use an owner-approved manual Stripe dashboard
   process, then record a redacted local support outcome. Owner/legal review
   required for refund eligibility, blocked-mail refunds, provider-failure
   refunds, duplicate-charge refunds, and dispute handling.

4. "What data do you store?"

   Support-safe answer: stamps.sh stores the data needed to run the account,
   preview and send mail, process payment status, prevent abuse, and support
   issues. This includes account/SSH identity records, drafts, letter content,
   rendered artifacts, postal addresses, saved recipients, address-validation
   evidence, order/payment status, checkout-link state, fulfillment status, and
   logs/events. Card numbers stay with Stripe. Do not enumerate specific stored
   address lines or letter body text in support replies.

5. "Can you delete my letter?"

   Current implementation does not yet have a complete self-service or
   support-safe deletion workflow for sent letters, rendered artifacts, address
   snapshots, or order/payment records. Support may accept a request and mark it
   for owner review, but must not promise deletion timing or scope until
   retention/deletion policy and tooling are approved. Legal review required.

6. "Why was my mail blocked?"

   Support-safe categories: address could not be validated, provider was
   unavailable, payment did not complete, payment/order state was inconsistent,
   fulfillment safety gate blocked submission, provider/configuration error,
   suspected abuse, prohibited content, high-risk mail, or postal/payment rule
   concern. Give the category and next step only; do not quote letter content,
   full addresses, raw provider statuses, or internal evidence details.

Owner dashboards and external consoles required for launch operations:

- Private production proof: Fly production app/Machines/releases/logs, Fly
  Managed Postgres backups, Stripe test-mode Checkout/Payments/Webhooks, DNS
  registrar for `stamps.sh`, GitHub release evidence, support inbox/tool, and
  operator access to `snailmail-admin` in the target environment.
- Public launch: all private-proof dashboards plus Stripe live-mode refunds,
  disputes, branding and payment-method settings; Lob live/test Address
  Verification, letter API logs, webhooks, billing, postage/account settings,
  and provider status; central log sink with agreed retention; uptime monitor
  for HTTPS `/healthz` and SSH TCP `23234`; and owner-accessible incident
  channel or paging target.

Owner decisions still required:

- Support channel owner, response window, escalation owner, and what users may
  safely include in tickets.
- Public refund/cancel policy, including duplicate charges, blocked mail,
  provider failures, user mistakes, and post-submission best-effort
  cancellation. Legal review required.
- Retention/deletion policy for drafts, sent letters, rendered artifacts,
  addresses, validation snapshots, logs, payment/order records, and provider
  evidence. Legal review required.
- Abuse/high-risk-mail policy and whether blocked mail is refunded, held for
  manual review, or refused outright. Legal review required.
- Public web copy describes the production product. Private proof invitations
  and operator runbooks carry any fake-provider, test-mode, or
  fulfillment-disabled caveats. Owner/legal review of refund, cancel, retention,
  and abuse policy is still required before public launch.
- Central log sink/retention and owner dashboard access before public launch.

## 17. Strong Recommendations

- Keep the terminal as the flagship experience. A web app can support account
  and billing flows later, and the first web surface should be the checkout
  bridge that makes SSH checkout feel first-party.
- Do not build a generic document-mailing platform first. Build the best
  terminal-native letter sender first.
- Spend and scope like a novelty microbusiness: enough engineering to protect
  users, money, private content, and real mail, but no professional-platform
  expansion until the market earns it.
- Drop mailed invites from the MVP roadmap. They can remain brand lore or a
  future stunt, but they should not consume engineering until there is an actual
  audience waiting for them.
- Preserve the command-line romance, but make the irreversible moments sober.
- Choose a narrow first mailing format and make it flawless.
- Make receipts and timelines beautiful. They are the emotional proof that the
  terminal affected the world.
- Treat rendering, payment, and fulfillment as three locked doors. The user must
  pass them in order, and the system must know exactly which door each letter is
  behind.
