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

Status as of 2026-06-01: not launch-approved. This is the operating layer needed
behind the production promise that paid letters are prepared, printed, and
mailed. It is not legal advice and not live-send approval.

Public pages should describe the production product. Staging, private-proof,
fake-provider, and test-mode caveats belong in proof invitations and operator
runbooks, not in public marketing pages.

#### Support Intake

Production support channel:

- Default channel: `support@stamps.sh`.
- Public pages already name this address, so public launch requires the mailbox
  to exist, receive external mail, have owner-controlled access, and have a
  named support owner before traffic opens.
- If the owner chooses a helpdesk instead of a bare inbox, it must still receive
  mail sent to `support@stamps.sh`.

First response template:

```text
Thanks for writing in. I can look into this without needing private letter
content.

Please send only:

- the short mail reference shown in the terminal, such as mail_...;
- the approximate send, checkout, or payment time;
- the payment or mail status text currently visible in the terminal;
- a redacted description of what went wrong.

Please do not send the letter body, full recipient or return addresses, card or
bank details, payment links, invite codes, provider URLs, screenshots containing
private mail content, or secrets.

If we need a specific redacted detail, we will ask for that exact detail.
```

Support intake checklist:

- [ ] Autoresponder or first human response uses the template above.
- [ ] Support owner can receive, reply, label, and close tickets from
  `support@stamps.sh`.
- [ ] Support owner can escalate payment, fulfillment, data, and abuse cases to
  the launch owner without copying private letter content into shared channels.
- [ ] Support owner can map a `mail_...` reference to internal evidence through
  a support-safe lookup or a documented owner-only fallback. Current gap:
  normal TUI surfaces show `mail_...`, but the admin lookup path is still
  internal-ID oriented.

#### Evidence And Redaction

Allowed in shared launch/support notes:

- customer-facing `mail_...` reference;
- redacted order, payment, address-validation, and fulfillment status;
- timestamps rounded or exact when useful;
- high-level provider state such as `submitted`, `accepted`, `rejected`,
  `unknown`, or `mailed`;
- support category, decision, and next action;
- whether a provider ID, checkout link, or validation ID is present, as a
  boolean only;
- redacted runbook result counts and pass/fail status.

Forbidden in shared launch/support notes:

- letter body or rendered PDF contents;
- full recipient or return addresses;
- checkout URLs, payment links, checkout tokens, or raw provider URLs;
- invite codes;
- raw Stripe, Lob, database, or provider object IDs;
- card numbers, bank details, payment method fingerprints, or dispute evidence
  containing card/bank data;
- API keys, webhook secrets, database URLs, bearer tokens, SSH private keys, or
  other secrets;
- raw provider payloads unless stored in an approved restricted evidence store
  with PII controls.

Operator tools must prefer redacted outputs. When a dashboard necessarily shows
sensitive values, operators may inspect them in that dashboard but must not copy
them into docs, tickets, chat, or launch notes.

#### Support Playbooks

Did my letter send?

1. Ask for the intake fields only: `mail_...`, approximate time, terminal
   status, and redacted issue description.
2. Resolve the `mail_...` reference to the internal order through the support
   lookup. If support-safe lookup is not implemented, escalate to the owner-only
   internal evidence path.
3. Run the redacted order detail path for the internal order. Confirm payment
   state, artifact match, address-validation status, and fulfillment status.
4. If there is a fulfillment submission, inspect local submission detail and
   provider state.
5. Reply with the highest trusted state: payment open, payment failed, paid but
   not queued, queued, submitted, accepted/mailed, rejected/failed, blocked, or
   unknown/reconciling. Do not claim postal delivery tracking unless a launch
   feature actually exposes it.

Paid but not queued:

1. Confirm the order is paid and the selected paid attempt matches the rendered
   artifact and page count.
2. Check address-validation and return-address gates.
3. Check whether fulfillment is paused, queueing failed, or the order is blocked
   by policy.
4. If queueing is safe and allowed, use the approved queue path. If not, hold
   the case for owner review and tell the user the letter is paid but not yet in
   the mailing queue.
5. If the product cannot mail it, follow the owner-approved refund or blocked
   mail policy.

Queued, submitted, or accepted by Lob:

1. Confirm local fulfillment submission status and timestamps.
2. Inspect Lob dashboard/API state using owner-approved access.
3. Check webhook delivery and local event ingestion.
4. Tell the user whether the letter is queued, sent to the print/mail provider,
   accepted for mailing, or mailed according to available provider state.
5. Do not expose Lob object IDs, provider URLs, full addresses, or raw provider
   statuses in the reply.

Provider rejected or unknown:

1. For `submission_unknown`, do not retry automatically. Inspect provider state
   first and reconcile whether a mailpiece exists.
2. If provider state shows a mailpiece, wait for webhook/provider convergence or
   handle through manual remediation. Do not release for retry.
3. If reconciliation proves no provider mailpiece exists, release only through
   the approved unknown-recovery path.
4. If rejected or failed, determine whether the cause is address, content,
   provider configuration, provider outage, or policy. Apply the failed/blocked
   mail policy and consider refund/resubmission only when approved.

Failed payment or duplicate charge:

1. Ask for `mail_...`, approximate payment time, terminal-visible status, and
   redacted issue description. Do not ask for card data.
2. Check Stripe payment state and local webhook/event state.
3. For failed, canceled, or expired payment, point the user back to the terminal
   retry or continue-payment path when available.
4. For duplicate charge, verify distinct successful charges for the same
   intended letter/order. Refund the duplicate manually in Stripe only under the
   owner-approved refund policy, then record a redacted support outcome.
5. If Stripe and local state disagree, escalate as a payment incident before
   queueing mail.

Cancel request before provider submission:

1. Verify payment, order, and fulfillment state.
2. If there is no provider submission and the order has not been claimed by a
   worker, stop queueing or hold the order through the approved operator path.
3. If paid, apply the cancellation/refund policy.
4. Reply that cancellation succeeded only after local state confirms no provider
   submission will occur.

Cancel request after provider submission:

1. Inspect provider state immediately.
2. If provider cancellation is available for the current state, attempt it from
   the provider dashboard/API using owner-approved access.
3. If the provider has accepted or mailed the letter, describe cancellation as
   best-effort and not guaranteed.
4. Apply the refund policy separately from provider cancellation. A provider
   cannot-cancel outcome does not automatically decide refund eligibility.

Refund request:

1. Verify payment, order, fulfillment, and provider state before promising a
   refund.
2. Classify the request: duplicate charge, payment without mail, provider
   rejection, blocked mail, address mistake, customer cancellation, outage, or
   other.
3. Apply the owner-approved refund policy.
4. Execute approved refunds in Stripe. Do not record raw Stripe IDs in shared
   notes.
5. Reply with the decision, refund status, and expected timing in plain
   language. Do not cite internal IDs.

Address validation confusion or block:

1. Ask for terminal-visible status and a redacted description, not the full
   address.
2. Check the validation category: missing required field, suggested correction,
   undeliverable, provider unavailable, stale validation, or selected-address
   mismatch.
3. Explain the category and next terminal action: edit, use suggested address,
   retry later, or contact support if the user believes the block is wrong.
4. If a paid order is blocked before provider submission, apply the
   failed/blocked mail policy.
5. Do not manually override address gates without owner approval.

Deletion or data request:

1. Acknowledge the request and collect only the support-safe identifiers needed
   to find the account/order.
2. Do not promise immediate deletion, complete deletion, or deletion of records
   needed for payment, fulfillment, abuse prevention, legal obligations,
   disputes, or audit.
3. Route to the owner/legal-approved retention/deletion process.
4. Record only redacted request status in shared notes.

Abuse or prohibited-mail report:

1. Preserve the report without copying private letter content into shared
   channels.
2. If there is an active unpaid or paid-but-unsubmitted order, place it on hold
   through the approved operator path if available.
3. Check payment, address, and fulfillment state; inspect provider state only
   when needed.
4. Apply the abuse/high-risk-mail policy: allow, hold for review, block, refund,
   refuse refund, or escalate to legal/provider.
5. For credible threats, illegal content, harassment, fraud, or provider/legal
   requests, escalate to owner/legal review.

#### Owner-Reviewable Policy Drafts

Refunds:

> We review refund requests case by case. We generally refund duplicate charges
> and payments for letters that stamps.sh cannot submit because of our system,
> provider, or operational failure. We may decline refunds for letters already
> submitted for printing and mailing, for user-entered address mistakes, or for
> mail blocked for abuse, safety, legal, postal, or payment-rule reasons.

Cancellation:

> You may contact support to request cancellation. If the letter has not yet
> been submitted to the print/mail provider, we will try to stop it. After
> provider submission, cancellation is best-effort and may not be possible.
> Refund eligibility is handled separately from whether cancellation succeeds.

Failed or blocked mail:

> If a paid letter cannot be mailed because of a stamps.sh or provider failure,
> support will review the order for resubmission or refund. If a letter is
> blocked because the address cannot be validated, the mail appears unsafe,
> abusive, illegal, undeliverable, or against postal/payment rules, stamps.sh may
> refuse to send it and may cancel or refund it according to the launch policy.

Duplicate charges:

> If the same intended letter is charged more than once, support will verify the
> duplicate successful payments and refund the extra charge through the payment
> processor.

User address mistakes:

> Users are responsible for entering and approving the intended recipient and
> return address. stamps.sh checks address deliverability before payment, but it
> cannot guarantee that user-approved address choices are correct for the
> intended recipient. Refunds for user address mistakes after provider
> submission are not guaranteed.

Retention and deletion:

> stamps.sh keeps letter, address, payment, mail, and support records while
> needed to provide the service, support users, prevent abuse, resolve disputes,
> and meet legal obligations. Users may request deletion, but some records may
> need to be retained or redacted instead of fully deleted.

Abuse and high-risk mail:

> stamps.sh is for individual personal letters. Do not use it for spam,
> harassment, threats, fraud, illegal material, evasion of postal/payment rules,
> or high-risk mail. stamps.sh may block, hold, cancel, refund, refuse refund,
> or report mail when needed to protect users, recipients, providers, or the
> service.

Support response expectations:

> Support is available by email at `support@stamps.sh`. For launch, support
> should acknowledge inbound support requests within the owner-approved response
> window, prioritize payment, privacy, abuse, and active-mailing issues first,
> and avoid requesting private letter content unless a specific redacted detail
> is necessary.

Owner/legal review is required before these drafts become final public policy.

#### Owner Dashboard Access Checklist

Launch owner access must be verified, with MFA where available, before public
launch. Do not paste secret values or raw customer/provider identifiers into
the verification record.

- [ ] Fly production app: app overview, Machines, releases, deployment history,
  process groups, app logs, secrets by name, IPs, certificates, and scale
  controls.
- [ ] Fly Managed Postgres: production cluster overview, backup creation,
  backup listing, restore controls, connection controls, and billing/capacity
  view.
- [ ] Stripe test and live modes: Payments, Checkout Sessions, webhook
  endpoints/events, refunds, disputes, branding, payment method settings,
  customer emails when available, and account/billing settings.
- [ ] Lob test and live modes: Letters, Address Verification logs, webhook
  endpoints/events, billing, postage/account settings, API mode separation, and
  provider status.
- [ ] DNS registrar for `stamps.sh`: apex, `www`, and `ssh` records,
  certificate validation records, TTL controls, and rollback access.
- [ ] GitHub: reviewed release commit, tags, deployment records, rollback
  reference, and access to the repository/security settings.
- [ ] Central logs: production API/SSHD/worker logs, agreed retention,
  redaction sampling, search by time/status/reference, and owner access.
- [ ] Uptime monitoring: HTTPS `GET /healthz`, public web availability, and SSH
  TCP `23234` checks with alert routing.
- [ ] Support inbox/tool: receive/reply, tagging, escalation, abuse/privacy
  handling, audit trail, and owner backup access.
- [ ] Incident channel or paging target: payment, fulfillment, provider,
  availability, abuse, and data-handling incidents have named responders.

#### Public Web Policy Review

Review target: `internal/web/public.go`. This review is for production launch
policy fit only; it should not add staging or private-proof disclaimers.

- `/support`: suitable production support posture if `support@stamps.sh` is
  live and staffed. It asks for a short mail reference, approximate time,
  terminal status, and redacted issue description. Policy gap: visible copy
  forbids letter text, full addresses, payment links, and card/bank details,
  but does not explicitly mention invite codes or provider URLs. The support
  intake template covers them; owner/Public Web should decide whether the page
  should also list them.
- `/faq`: suitable for the intended production product. It promises that after
  payment the approved letter is queued to be printed and mailed, which is the
  public launch promise. Go/no-go dependency: live fulfillment, support, refund,
  cancellation, and blocked-mail policies must be ready behind that promise.
- `/privacy`: conservative and supportable because it says data is kept while
  needed for delivery, receipts, support, abuse prevention, or legal
  obligations, and does not promise self-service deletion. Legal gap: final
  privacy policy needs owner/legal review for retention periods, deletion
  limits, provider sharing, logs, and support access.
- `/terms`: not final legal terms. Production copy accurately says payment
  follows preview/price and paid letters are prepared for printing/mailing.
  Policy gaps: refund/cancellation eligibility, user address mistakes,
  duplicate charges, blocked mail, abuse holds, dispute handling, and
  post-provider-submission cancellation need owner/legal approval.
- `/pricing`: matches the current app pricing policy: USD 299 cents for the
  first page and 49 cents for each additional page. Production owner must
  confirm final pricing, whether taxes or pass-through fees can ever apply, and
  that Stripe Checkout line-item copy stays aligned.

#### Go/No-Go Before Public Launch

- [ ] `support@stamps.sh` is live, monitored, and has owner backup access.
- [ ] Support-safe `mail_...` lookup exists or an owner-only fallback is
  documented and tested without exposing private content in shared notes.
- [ ] Support playbooks above are accepted by the owner and available during
  launch.
- [ ] Refund, cancellation, failed/blocked mail, duplicate charge, address
  mistake, deletion, and abuse policies are owner-approved; legal review is
  complete for Privacy/Terms.
- [ ] Stripe live-mode refunds/disputes/webhooks and Lob live-mode
  letters/verification/webhooks are owner-accessible.
- [ ] Production logs are centrally retained, sampled for redaction, and
  searchable by time/status/reference without copying sensitive data.
- [ ] HTTPS `/healthz`, public web, and SSH TCP `23234` uptime checks alert the
  owner/operator.
- [ ] Provider submission pause/kill switch, refund path, and
  `submission_unknown` recovery path are known to the launch operator.
- [ ] Public Support/FAQ/Privacy/Terms/Pricing copy is approved for production
  policy fit, not proof-mode caveats.

#### Owner Decisions Still Required

- Confirm `support@stamps.sh` ownership, tool/inbox, backup owner, response
  window, and escalation channel.
- Approve public refund and cancellation policy, including duplicate charges,
  provider failures, blocked mail, user address mistakes, and post-submission
  best-effort cancellation. Legal review required.
- Approve retention/deletion policy for drafts, sent letters, rendered
  artifacts, addresses, validation snapshots, logs, support tickets,
  payment/order records, and provider evidence. Legal review required.
- Approve abuse/high-risk-mail policy, including whether blocked mail is
  refunded, held for manual review, refused without refund, or escalated.
  Legal review required.
- Confirm final pricing/tax/fee posture and Stripe Checkout payment-method
  settings.
- Approve central log sink, retention period, uptime monitor, and owner
  dashboard access before public launch.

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
