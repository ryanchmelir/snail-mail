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

Status as of 2026-06-02: not launch-approved. This is the operating layer needed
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
- Non-invasive DNS check on 2026-06-02: `stamps.sh` has MX records pointing to
  Porkbun forwarding hosts and an SPF record that includes Porkbun. This
  confirms domain-level mail routing exists; it does not prove the
  `support@stamps.sh` mailbox exists, receives mail, or has owner access.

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

- [x] Domain-level mail routing checked for `stamps.sh`.
- [ ] Owner confirms `support@stamps.sh` mailbox or forwarding rule exists.
- [ ] Owner sends an external test email to `support@stamps.sh`, receives it in
  the support tool/inbox, and replies from the approved support identity.
- [ ] Owner backup access is verified without sharing mailbox credentials in
  docs or chat.
- [ ] Autoresponder or first human response uses the template above.
- [ ] Support owner can receive, reply, label, and close tickets from
  `support@stamps.sh`.
- [ ] Support owner can escalate payment, fulfillment, data, and abuse cases to
  the launch owner without copying private letter content into shared channels.
- [x] Support owner can map a `mail_...` reference to internal evidence through
  a support-safe lookup. Staging proof on 2026-06-02 found a paid staging order
  by `mail_...` and returned redacted payment, checkout, address-summary,
  fulfillment, and next-action evidence.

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

#### Launch-Day Operator Checklist

Use this as the short decision sheet during launch. Every response starts from
the support-safe intake fields and follows the redaction rules above.

- Paid not queued: verify paid order, paid attempt, artifact match, recipient
  validation, return-address validation, fulfillment pause/kill-switch state,
  and whether a fulfillment submission exists. Queue only through the approved
  operator path; otherwise hold for owner review and apply refund/blocked-mail
  policy.
- Queued/submitted/accepted: verify local submission status, timestamps, webhook
  events, and Lob dashboard/API state. Reply with the high-level state only:
  queued, submitted to print/mail provider, accepted, or mailed.
- Lob rejected/unknown: inspect local submission detail and Lob state before
  retry. For `submission_unknown`, do not retry until reconciliation proves no
  provider mailpiece exists. Apply failed/blocked-mail policy for rejected
  submissions.
- Duplicate/failed payment: inspect Stripe and local payment state. For failed,
  canceled, or expired payment, direct the user to retry/continue payment when
  available. For duplicate successful charges, refund the duplicate in Stripe
  only under owner-approved policy.
- Cancel/refund before submission: verify no provider submission exists and no
  worker has claimed the order. Hold/stop queueing through approved tooling,
  then apply cancellation/refund policy.
- Cancel/refund after submission: inspect Lob immediately. Attempt provider
  cancellation only if the current provider state supports it. Treat
  cancellation as best-effort and decide refund separately.
- Address blocked: identify the category without asking for the full address:
  missing field, suggested correction, undeliverable, provider unavailable,
  stale validation, or selected-address mismatch. Explain the next terminal
  action and do not manually override gates without owner approval.
- Deletion/data request: acknowledge, collect support-safe identifiers only,
  and route to the owner/legal-approved retention/deletion process. Do not
  promise immediate or complete deletion.
- Abuse/report: preserve the report without copying private content into shared
  channels, hold active unpaid or unsubmitted paid mail when approved tooling
  exists, and escalate credible threats, illegal content, harassment, fraud, or
  provider/legal requests to owner/legal review.

#### First-Response Templates By Case

All templates must omit letter body, full addresses, checkout URLs, invite
codes, raw provider IDs/URLs, card/bank data, and secrets.

Paid not queued:

```text
Thanks for the note. I found the payment state and am checking why the letter
has not entered the mailing queue yet. I do not need the letter body or full
addresses. I will reply with the mailing-queue status or the next support action.
```

Queued/submitted/accepted:

```text
Thanks. The letter is in the mailing workflow. Current status: <queued,
submitted to the print/mail provider, accepted, or mailed>. I am keeping the
reply high level so private mail details stay out of email.
```

Lob rejected/unknown:

```text
Thanks. The print/mail provider state needs review before we retry or make any
refund decision. I am reconciling the provider status now and will follow up
with either the next mailing action or the support decision.
```

Duplicate or failed payment:

```text
Thanks. Please do not send card numbers, bank details, or payment links. I am
checking the payment status using the mail reference and approximate payment
time. If there is a duplicate successful charge, we will review it under the
refund policy.
```

Cancel/refund before provider submission:

```text
Thanks. I am checking whether the letter has already been submitted to the
print/mail provider. If it has not been submitted, we will try to stop it and
then review any refund under the cancellation policy.
```

Cancel/refund after provider submission:

```text
Thanks. The letter may already be with the print/mail provider, so cancellation
is best-effort and may not be possible. I am checking the provider state now.
Refund eligibility is reviewed separately from whether cancellation succeeds.
```

Address blocked:

```text
Thanks. Please do not send the full address by email. Send only the visible
terminal status and a redacted description. I will check whether this is an
address correction, undeliverable-address, provider-unavailable, or stale-check
case and reply with the next terminal action.
```

Deletion/data request:

```text
Thanks. I can route this as a data request. Please send only the mail reference
or account-identifying detail we ask for, not letter contents or full addresses.
Some records may need to be retained for payment, mailing, abuse-prevention,
dispute, or legal reasons.
```

Abuse/report:

```text
Thanks for reporting this. Please avoid forwarding private letter content unless
we ask for a specific redacted detail. We will review the report under the
abuse/high-risk-mail policy and take action when needed to protect users,
recipients, providers, or the service.
```

#### Launch-Day Support Drill - 2026-06-02

Scope: owner-facing dry run of support operations using the support intake,
redaction rules, launch-day operator checklist, and first-response templates
above. Public product copy was not changed and no staging/private-proof
disclaimers were added.

Support inbox confirmation:

- Domain-level mail routing: pass. `stamps.sh` resolves MX records to Porkbun
  forwarding hosts and publishes SPF that includes Porkbun.
- `support@stamps.sh` mailbox or forwarding rule exists: not confirmed from
  this repo run.
- External receipt test to `support@stamps.sh`: not confirmed from this repo
  run.
- Reply from approved support identity: not confirmed from this repo run.
- Owner backup access to support inbox/tool: not confirmed from this repo run.

Redacted drill evidence used:

| Case | Allowed evidence for the drill | Operator result | Remaining gap |
| --- | --- | --- | --- |
| Paid not queued | Synthetic `mail_...` reference, approximate paid time, terminal status `paid / waiting for queue`, redacted payment state `succeeded`, fulfillment state `not queued`. | Send paid-not-queued first response, verify no provider submission exists, check pause/kill-switch state, and hold for owner review if it cannot be queued safely. | Support-safe search beyond exact `mail_...`, successful cancel/hold apply proof, and local support/refund outcome recording. |
| Submitted/accepted | Synthetic `mail_...` reference, approximate send time, terminal status `submitted`, local state `submitted/accepted`, high-level provider state `accepted`. | Send queued/submitted/accepted first response with only high-level mailing state. Do not expose provider object IDs, URLs, full addresses, or raw webhook payloads. | Owner Lob dashboard/API access and production support lookup proof. |
| Rejected/unknown | Synthetic `mail_...` reference, approximate send time, terminal status `needs review`, local state `submission_unknown` or `rejected`, high-level provider state `unknown/rejected`. | Send rejected/unknown first response, inspect provider state before retry, and apply failed/blocked-mail policy after reconciliation. | Provider cancellation/reconciliation note path and owner Lob access. |
| Cancel/refund | Synthetic `mail_...` reference, approximate paid/send time, terminal status `cancel requested`, redacted payment state `succeeded`, high-level fulfillment state `not submitted` or `submitted`. | Before submission: attempt approved hold/cancel path and apply refund policy. After submission: attempt provider cancellation only if available and explain best-effort cancellation. | Cancel-before-submission apply proof, provider cancellation attempt record, and local refund outcome recording. |
| Address block | Synthetic `mail_...` reference when paid, approximate time, terminal status `address blocked`, category-level validation reason only. | Send address-blocked first response, explain the category and next terminal action, and avoid full-address collection or manual override. | Production proof across all address-validation summary states. |
| Data request | Synthetic `mail_...` reference or support-safe account clue, request type `delete/export`, no letter body or full addresses. | Send deletion/data request first response and route to owner/legal-approved retention/deletion workflow. | Operator-safe export/delete/redact workflow and legal-approved retention exceptions. |
| Abuse report | Synthetic `mail_...` reference when available, redacted report category, active-state hint `unpaid / paid not submitted / submitted`, no private letter content. | Send abuse/report first response, preserve only redacted report facts, hold active unsubmitted mail when tooling exists, and escalate credible threats, illegal content, harassment, fraud, or provider/legal requests. | Abuse/manual-review hold tooling and named owner/legal escalation path. |

Template walkthrough:

- Paid not queued: template is usable. Operator can give a high-level
  "checking mailing queue" response without asking for private content.
  Support-safe `mail_...` lookup is available in staging. Remaining gaps are
  successful pre-provider cancellation apply proof on an owner-approved pending
  target and local refund/support outcome recording if the paid letter cannot
  be mailed.
- Queued/submitted/accepted: template is usable. Operator can reply with
  high-level queue/provider state. Depends on owner access to Lob and local
  fulfillment detail.
- Provider rejected/unknown: template is usable. Operator must inspect provider
  state before retry and must not expose raw provider identifiers. Blocked on
  provider cancellation/reconciliation record; unknown recovery commands exist
  once an internal submission ID is known.
- Duplicate or failed payment: template is usable. Stripe dashboard can verify
  payment state and manual refunds, but support still needs local
  refund/support outcome recording without DB edits.
- Cancel/refund before provider submission: template is usable. Blocked on
  successful pre-provider cancellation apply proof on an owner-approved pending
  target and local refund outcome recording.
- Cancel/refund after provider submission: template is usable and correctly
  frames cancellation as best-effort. Blocked on provider cancellation attempt
  recording and local refund outcome recording.
- Address blocked: template is usable and avoids full-address collection.
  Redacted address-validation support summaries are available in staging.
  Remaining gap is production proof across the full set of possible summary
  states.
- Deletion/data request: template is usable and avoids overpromising deletion.
  Blocked on owner/legal-approved retention/deletion workflow and
  operator-safe export/delete/redact tooling.
- Abuse/report: template is usable and avoids asking for private content.
  Blocked on abuse/manual-review hold tooling and owner/legal escalation
  process for high-risk cases.

Cases that still require missing or partially proven admin surfaces:

- Support-safe order/search view beyond exact `mail_...` lookup: cases where
  the customer lacks a usable mail reference.
- Successful hold/cancel-before-submission apply proof on an owner-approved
  pending unsubmitted target: paid not queued, cancel/refund before submission,
  abuse/report, and active blocked-mail review. The command exists and unsafe
  rows are refused in staging.
- Local refund/support outcome record: duplicate payment, refund request,
  failed/blocked mail, cancel before submission, and cancel after submission.
- Provider cancellation/reconciliation record: provider rejected/unknown and
  cancel/refund after provider submission.
- Data request workflow: deletion/data request.
- Abuse/manual-review hold: abuse/report and prohibited/high-risk mail review.
- Broader support-safe address-validation proof across all summary states:
  address blocked.

Dry-run go/no-go note:

- Private production proof: no-go until `support@stamps.sh` receipt/reply,
  support owner and backup-owner access, owner and backup-owner access to the
  launch-day dashboards/tools above, named support/payment/fulfillment/platform/
  policy owners, and production/release-candidate support lookup are verified
  against the proof environment.
- Public launch: no-go until the private-proof blockers are resolved, owner
  dashboard access is verified for live Stripe/Lob/log/uptime/support surfaces,
  refund/cancel/deletion/abuse policies are approved, and the missing support
  admin surfaces are implemented or explicitly accepted as launch risks by the
  owner.

#### Owner-Approved Operational Support Policies

Status: operationally owner-approved for launch readiness by the
2026-06-02 Launch Operations / Trust instruction. These policies govern support
operations, but they are not a substitute for final legal review before public
Privacy or Terms publication.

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

Owner/legal review is still required before these policies become final public
legal terms.

#### Owner Dashboard Access Checklist

Launch owner access must be verified, with MFA where available, before public
launch. Do not paste secret values or raw customer/provider identifiers into
the verification record.

Access verification status as of 2026-06-02: not confirmed by this repo run.
Each item needs an owner, backup owner, MFA/access check, and a redacted
verification note before public launch.

- [ ] Fly production app: look at app overview, Machines, releases, deployment
  history, process groups, app logs, secrets by name, IPs, certificates, and
  scale controls. Use for deploy/rollback, process health, SSH/HTTPS routing,
  and emergency scale-down.
- [ ] Fly Managed Postgres: look at production cluster overview, backup
  creation, backup listing, restore controls, connection controls, and
  billing/capacity view. Use for backup/restore evidence and database incident
  triage without ad hoc customer-data queries.
- [ ] Stripe test and live modes: look at Payments, Checkout Sessions, webhook
  endpoints/events, refunds, disputes, branding, payment method settings,
  customer emails when available, and account/billing settings. Use for payment
  support, duplicate-charge verification, manual refunds, webhook failures, and
  disputes.
- [ ] Lob test and live modes: look at Letters, Address Verification logs,
  webhook endpoints/events, billing, postage/account settings, API mode
  separation, and provider status. Use for provider acceptance/rejection,
  address-validation evidence, provider cancellation attempts, postage/billing,
  and webhook drift.
- [ ] DNS registrar for `stamps.sh`: look at apex, `www`, and `ssh` records,
  certificate validation records, TTL controls, mail routing, and rollback
  access. Use for web/SSH/mail routing incidents.
- [ ] GitHub: look at reviewed release commit, tags, deployment records,
  rollback reference, and repository/security settings. Use for release
  evidence and rollback coordination.
- [ ] Central logs: look at production API/SSHD/worker logs, agreed retention,
  redaction sampling, search by time/status/reference, and owner access. Use
  for payment webhook, fulfillment, availability, and incident evidence.
- [ ] Uptime monitoring: look at HTTPS `GET /healthz`, public web availability,
  and SSH TCP `23234` checks with alert routing. Use for availability triage and
  launch-day alerting.
- [ ] Support inbox/tool: look at receive/reply, tagging, escalation,
  abuse/privacy handling, audit trail, and owner backup access. Use for all
  customer intake and support decision records.
- [ ] Incident channel or paging target: look at payment, fulfillment, provider,
  availability, abuse, and data-handling incident responders. Use for escalation
  and launch-day ownership.

Launch-day ownership map:

- Support owner: owns inbound support, redacted intake, first responses, ticket
  status, and escalation.
- Payment owner: owns Stripe dashboard checks, webhook/payment incidents,
  duplicate-charge verification, refunds, and disputes.
- Fulfillment owner: owns queue state, Lob dashboard/API checks, provider
  rejection/unknown reconciliation, cancellation attempts, and kill-switch use.
- Platform owner: owns Fly, DNS, logs, uptime monitors, deploy rollback, backup
  posture, and SSH/HTTPS availability.
- Policy/legal owner: owns refund/cancel exceptions, deletion/data requests,
  abuse/high-risk-mail decisions, and final Privacy/Terms approval.

#### Owner Launch Readiness Record - 2026-06-02

This record captures what could be verified from the local repo/operator
environment without recording secrets or raw customer/provider identifiers.

Support inbox:

- Domain-level mail routing: pass. `stamps.sh` MX resolves to Porkbun
  forwarding hosts and SPF includes Porkbun. Public DNS also points
  `stamps.sh` nameservers at Porkbun.
- `support@stamps.sh` mailbox/forwarding rule: not verified. Requires owner
  confirmation from the mail provider or support tool.
- Receipt proof: not verified. Requires an external test email to
  `support@stamps.sh` and receipt in the support inbox/tool.
- Reply proof: not verified. Requires a reply from the approved support
  identity.
- Backup-owner access: not verified. Requires backup owner login/access check
  without sharing credentials in docs or chat.

Dashboard/access proof:

- Fly: partial pass. Local `flyctl` auth can see the `stamps-sh` org and
  staging resources. Production Fly app, production Managed Postgres, and a Fly
  Log Shipper app are not visible in the org as of this check, so production
  Fly app/MPG/log dashboard access is not complete.
- Stripe: partial pass. Stripe CLI can retrieve the account object with raw
  account identifier redacted from evidence; the account object reports payments
  and payouts enabled, details submitted, United States country, and USD default
  currency. The CLI can also list Checkout Sessions, webhook endpoints, refunds,
  and disputes in aggregate without recording raw object IDs. Owner/backup-owner
  dashboard access, live/test mode separation, branding, and payment-method
  settings are not fully verified.
- Lob: not verified. Live/test Letters, Address Verification logs, webhooks,
  billing, postage/account settings, and provider status access require owner
  dashboard/API access. No local Lob CLI was available in this proof run.
- DNS registrar: not verified. Public DNS can be queried, but registrar access
  for `stamps.sh` records, TTLs, mail routing, and rollback controls requires
  owner dashboard access.
- GitHub: partial local evidence only. The local repo remote points at the
  expected GitHub repository and `origin/main` is reachable, but owner dashboard
  access, backup-owner access, security settings, release evidence, and rollback
  permissions were not verified.
- Better Stack Logs: not verified. Production log sink, Fly Log Shipper
  provisioning, 30-day retention, search, redaction sampling, and owner/
  backup-owner access remain unproven. No local Better Stack or Logtail CLI was
  available in this proof run.
- Uptime checks: not verified. No owner monitor dashboard/access proof exists.
  Ad hoc HTTPS checks for `/healthz` and `/` failed during this run with a TLS
  handshake error. This remains a public-launch blocker until production HTTPS
  and Better Stack monitoring are green.
- Support inbox/tool: not verified beyond public DNS mail routing.
- Incident channel: not verified. Named responders and owner-accessible
  incident channel/paging target remain unproven.

Finalized ops tooling choices:

- Central log sink: Better Stack Logs through Fly Log Shipper, scoped to
  production app logs with subject filter `logs.snailmail-production.>`.
  Initial retention target remains 30 days unless owner/legal approves a
  different data posture. Verification requires live-tail/search proof for API,
  SSHD, and future worker logs without copying sensitive values into notes.
- Uptime monitor: Better Stack Uptime. Required monitors are HTTPS
  `https://stamps.sh/healthz`, public web `https://stamps.sh/`, and TCP
  `stamps.sh:23234` for SSH. Alerts route to the owner-approved incident
  channel.
- Incident channel: Better Stack incident/on-call routing is the preferred
  default if the owner has no existing incident tool. If the owner already has
  Slack, PagerDuty, or email incident routing, Better Stack alerts may target
  that channel instead, but owner and backup-owner access must be recorded.

#### Private Production Proof Gate Record - 2026-06-02

Scope: private production proof blockers only. Evidence below comes from the
local/operator environment and public DNS/network checks. It intentionally omits
secrets, raw provider/customer identifiers, full addresses, letter contents,
checkout URLs, invite codes, and raw provider URLs.

| Gate | Redacted evidence attempted | Private-proof status |
| --- | --- | --- |
| `support@stamps.sh` receipt and reply | Public DNS mail routing passes: MX resolves to Porkbun forwarding hosts, SPF includes Porkbun, and nameservers are Porkbun. No support-inbox login, received test message, or reply-from-support proof was available in this run. | Blocker: receipt/reply is not verified. |
| Backup-owner support inbox access | No backup-owner support inbox/tool login or role check was available in this run. | Blocker: backup-owner access is not verified. |
| Fly owner/backup-owner access | Local `flyctl` can see the `stamps-sh` org and reports the current operator has admin permission. The org member list shows one redacted admin member. App/MPG lists show a builder app, staging app, and staging Managed Postgres only. No production Fly app, production Managed Postgres, or Fly Log Shipper app was visible. | Partial pass: current Fly org admin access is verified. Blockers: backup-owner access, production Fly app/MPG, and Fly Log Shipper are not verified. |
| Stripe owner/backup-owner access | Stripe CLI can read the account object in redacted form, account settings keys, aggregate Checkout Session/refund/dispute collections, two enabled webhook endpoints, and one active payment-method configuration without recording raw object IDs or URLs. Dashboard team access, backup-owner access, live/test mode review, and dashboard branding review were not verified. | Partial pass: Stripe API operational read access is verified. Blockers: dashboard/team and backup-owner access are not verified. |
| Lob owner/backup-owner access | No local Lob CLI or dashboard/API proof was available in this run. | Blocker: Lob owner/backup-owner access is not verified. |
| DNS owner/backup-owner access | Public DNS is queryable and points `stamps.sh` nameservers at Porkbun. Registrar login, backup-owner access, TTL controls, mail routing controls, and rollback controls were not verified. | Blocker: DNS registrar owner/backup-owner access is not verified. |
| GitHub owner/backup-owner access | Local git remote points at the expected repository and `origin/main` is reachable with commit SHA redacted. GitHub dashboard owner access, backup-owner access, security settings, release evidence, and rollback permissions were not verified. | Blocker: GitHub launch access is not verified. |
| Better Stack Logs retention/search/redaction proof | No Better Stack or Logtail CLI was available. No Better Stack dashboard proof, Fly Log Shipper app, 30-day retention setting, log search, or redaction sample was available. | Blocker: log sink retention/search/redaction proof is not verified. |
| Better Stack Uptime monitors | No Better Stack Uptime dashboard proof was available. Ad hoc HTTPS checks for `https://stamps.sh/healthz` and `https://stamps.sh/` failed with TLS handshake errors. Plain HTTP `/` returned 200 and plain HTTP `/healthz` redirected, but the required HTTPS monitors are not green. A bounded TCP check for `stamps.sh:23234` timed out. | Blocker: `/healthz`, `/`, and TCP `23234` monitors are not verified and the required live endpoints are not green from this environment. |
| Support tooling owner/backup-owner access | No support inbox/tool dashboard proof, receive/reply audit trail, tagging, or escalation workflow was available beyond public DNS mail routing. | Blocker: support tooling access is not verified. |
| Incident channel owner/backup-owner access | No incident channel, paging route, named responder list, or backup-owner access proof was available in this run. | Blocker: incident channel access is not verified. |

Closure attempt from `codex/launch-ops-private-proof-gates`:

- Available local tools were limited to `flyctl`, `stripe`, `curl`, `jq`, `nc`,
  `openssl`, and local `mail`. No non-interactive environment variable names
  were present for Better Stack, Logtail, Lob, Porkbun/DNS, support mailbox
  SMTP/IMAP, GitHub dashboard, support tooling, or incident-channel
  provisioning.
- Support receipt/reply was not attempted with local `mail` because no support
  mailbox, SMTP, IMAP, forwarding, or support-tool access was available to prove
  receipt or reply. Sending a blind message would not satisfy the gate.
- Fly proof improved but remains blocked for private proof: the current operator
  has Fly org admin permission, but the org member list shows only one member.
  No backup owner, production app, production Managed Postgres, or Fly Log
  Shipper app was visible.
- Stripe proof improved but remains blocked for private proof: the CLI can read
  account/settings/payment-method/webhook information in aggregate, but Stripe
  team membership, backup-owner access, and dashboard-only branding/live-test
  review remain unavailable from this environment.
- Live endpoint probes remained red for the required monitors: HTTPS `/healthz`
  and `/` failed during TLS handshake, and TCP `stamps.sh:23234` timed out.
  Plain HTTP `/` returned 200, but that does not satisfy the HTTPS monitor gate.
- Better Stack Logs was not provisioned from this environment because no Better
  Stack source token, ingest host, owner dashboard access, or production Fly app
  scope was available. Creating an unconfigured Fly Log Shipper app would not
  satisfy the private-proof gate.
- Better Stack Uptime monitors were not provisioned from this environment
  because no Better Stack API/dashboard access or incident-channel target was
  available, and the live endpoints are not green.

Green evidence required before private proof:

- Support inbox: redacted external test timestamp, receipt in the support tool,
  reply from the approved support identity, owner access check, and backup-owner
  access check.
- Owner/backup-owner dashboards: redacted role/access checks for Fly, Stripe,
  Lob, DNS registrar, GitHub, Better Stack Logs, Better Stack Uptime, support
  tooling, and incident channel. Notes must not include raw account IDs,
  provider object IDs, invite codes, secrets, or customer data.
- Better Stack Logs: deployed Fly Log Shipper scoped to production app logs,
  Better Stack source retention set to 30 days or an owner-approved exception,
  searchable API/SSHD/future-worker log evidence by time/status/reference, and a
  redaction sample showing no secrets, checkout URLs/tokens, provider IDs/URLs,
  database URLs, full addresses, letter bodies, invite codes, or PDF bytes.
- Better Stack Uptime: green monitors for `https://stamps.sh/healthz`,
  `https://stamps.sh/`, and TCP `stamps.sh:23234`, with alert routing to the
  owner-approved incident channel and backup-owner access verified.

Closure update from `codex/launch-ops-private-proof-closure` on 2026-06-03:

| Gate | Green evidence | Red evidence | Exact owner action needed |
| --- | --- | --- | --- |
| `support@stamps.sh` receipt proof | Domain routing is green: MX resolves to Porkbun forwarding hosts, SPF includes Porkbun, and nameservers point at Porkbun. | No support inbox, support tool, SMTP, IMAP, or forwarding-login access was available to confirm a received test message. | Send an external test email to `support@stamps.sh`, confirm it appears in the support inbox/tool, and record only redacted timestamp, sender domain class, inbox/tool status, and ticket/thread status. |
| `support@stamps.sh` reply proof | Public support identity is documented. | Local `mail` exists, but no approved support mailbox/send identity was available; sending a blind message would not prove reply capability. | Reply from the approved support identity to the external test thread and record redacted timestamp plus reply status, not message contents. |
| Backup-owner inbox access | None. | No backup-owner inbox/support-tool login or role evidence was available. | Add or verify backup-owner access in the support inbox/tool and record redacted role/access confirmation. |
| Fly owner/backup-owner access | Current operator Fly org admin access is green: `flyctl orgs show` reports admin permission for `stamps-sh`. | Fly org shows one redacted admin member; no backup owner. App/MPG lists show only a builder app, staging app, and staging Managed Postgres; no production app, production MPG, or Fly Log Shipper app. | Add backup owner to Fly, create or expose production app/MPG if private proof will use them, and verify production Machines, releases, logs, certificates, backups, and backup-owner access. |
| Stripe owner/backup-owner access | Stripe CLI can read the account object in redacted form, account settings keys, enabled webhook endpoint count, active payment-method configuration count, and aggregate Checkout/refund/dispute collections. | CLI proof does not verify Stripe dashboard team access, backup-owner access, live/test mode review, branding, or dashboard-only controls. | Verify owner and backup-owner dashboard roles, live/test mode access, Checkout Sessions, webhooks, refunds, disputes, branding, and payment-method settings; record counts/status only. |
| Lob owner/backup-owner access | None. | No Lob CLI, API token, dashboard access, or backup-owner evidence was available. | Verify owner and backup-owner Lob dashboard/API access for live/test Letters, Address Verification logs, webhooks, billing, postage/account settings, and provider status; record only high-level counts/status. |
| DNS registrar owner/backup-owner access | Public DNS is queryable and points mail/nameservers at Porkbun. | Registrar login, backup-owner access, TTL controls, mail routing controls, and rollback controls were not available. | Verify owner and backup-owner registrar access for apex, `www`, `ssh`, certificates, MX/SPF/mail routing, TTLs, and rollback controls. |
| GitHub owner/backup-owner access | `origin/main` is reachable with commit SHA redacted. | No `gh` CLI or GitHub dashboard/team evidence was available; backup-owner access, security settings, release evidence, and rollback permissions remain unverified. | Verify owner and backup-owner GitHub access, repository/security settings, release evidence, protected branch/rollback permissions, and record redacted role/status only. |
| Better Stack Logs/Uptime owner access | None. | No Better Stack CLI/API token, dashboard access, source, team, or backup-owner evidence was available. | Verify owner and backup-owner Better Stack access for Logs and Uptime, including source/monitor ownership and alert routing. |
| Support tooling owner/backup-owner access | None. | No support-tool dashboard, receive/reply audit trail, tagging, escalation workflow, or backup-owner proof was available. | Verify support-tool owner and backup-owner access, intake tagging, escalation, abuse/privacy handling, and audit trail using redacted ticket/thread metadata. |
| Incident channel owner/backup-owner access | None. | No incident channel, paging route, named responder list, alert integration, or backup-owner proof was available. | Create or verify the incident channel/paging route, add owner and backup owner, and record redacted responder/route status for payment, fulfillment, provider, availability, abuse, and data incidents. |
| Production HTTPS `/healthz` availability | Plain HTTP `/healthz` redirects. | Required HTTPS `/healthz` failed during TLS handshake. | Fix production TLS/certificate/routing so `https://stamps.sh/healthz` returns the expected healthy response from public internet. |
| Production HTTPS `/` availability | Plain HTTP `/` returned 200. | Required HTTPS `/` failed during TLS handshake. | Fix production TLS/certificate/routing so `https://stamps.sh/` returns a public web response from public internet. |
| Production TCP `23234` availability | None. | Bounded TCP probe to `stamps.sh:23234` timed out. | Fix DNS/Fly TCP routing, dedicated IP/listener/firewall/process availability for SSH TCP `23234`, then record a green public TCP check. |
| Better Stack Logs source and Fly Log Shipper readiness | None. | No Better Stack source token/ingest host/API access, production Fly app scope, or Fly Log Shipper app was available; no 30-day retention/search/redaction proof. | Provision Better Stack Logs source, set 30-day retention, deploy Fly Log Shipper scoped to production app logs, verify searchable API/SSHD/future-worker logs, and record a redaction sample without sensitive values. |
| Better Stack Uptime monitor readiness | None. | No Better Stack API/dashboard access or incident target was available; required HTTPS and TCP endpoints are not green. | After endpoint fixes, create Better Stack monitors for `https://stamps.sh/healthz`, `https://stamps.sh/`, and TCP `stamps.sh:23234`, route alerts to the incident channel, and verify owner/backup-owner access. |

Owner-provided launch ops evidence update on 2026-06-03 at 10:25 PM ET:

Scope: owner-provided evidence only. This update supersedes earlier local-only
red rows where the owner explicitly marked a gate green. Do not paste raw Better
Stack tokens, Fly tokens, provider IDs, email contents, checkout URLs, database
URLs, or secrets into shared notes.

| Gate | Green evidence | Red or pending evidence | Exact owner action needed |
| --- | --- | --- | --- |
| `support@stamps.sh` receipt proof | Owner marked support inbox green. | Underlying receipt artifact is not copied into shared docs. | Retain the private receipt proof in the support tool and record only redacted timestamp/thread status if needed. |
| `support@stamps.sh` reply proof | Owner marked support inbox green. | Email contents are not copied into shared docs. | Retain the private reply proof in the support tool and record only redacted timestamp/reply status if needed. |
| Backup-owner support inbox access | Owner marked backup owner green. | No backup-owner identity or invite details are copied into shared docs. | Retain private role/access evidence; shared notes should say only that backup-owner support access is green. |
| Lob operational access | Owner confirmed Lob test Letters, Address Verification logs, webhook config, billing, postage, and account settings are visible. | Lob live Letters do not exist yet. Lob webhook event logs have no observed events yet. | After first live Letter or Lob webhook event, record only high-level presence/status/counts, not raw provider IDs, event IDs, or provider URLs. |
| Stripe access | Owner marked Stripe access green. | No raw Stripe object IDs, Checkout URLs, payment links, or dashboard screenshots are copied into shared docs. | Retain private owner/backup-owner role proof; shared notes should record only high-level access/status. |
| Better Stack account and Uptime | Owner confirmed Better Stack account exists, HTTPS uptime monitors are created, and email alerts route to `hello@stamps.sh`. | TCP `stamps.sh:23234` monitor is not created because Better Stack TCP monitoring requires an upgrade. | Upgrade Better Stack or approve an equivalent TCP monitor before the TCP monitor gate can go green; verify `hello@stamps.sh` alert receipt and backup-owner access without copying alert contents. |
| Better Stack Logs source | Owner confirmed Better Stack Logs source exists and the free plan/cost is selected. | Fly Log Shipper readiness, 30-day retention, search proof, and redaction sample are not yet recorded in shared docs. | Record source retention. If the free plan does not meet the 30-day target, approve an exception or upgrade. Deploy/prove Fly Log Shipper and record search/redaction evidence without sensitive values. |
| Fly, DNS registrar, GitHub, support tooling, and incident channel access | No new owner-provided update in this evidence set, except support inbox/backup-owner and Better Stack email alert routing noted above. | Owner/backup-owner role evidence for these surfaces remains unrecorded in this update. | Record redacted owner and backup-owner role/access status for each surface, or explicitly link to the private evidence owner without copying secrets or invite details. |

Deferred SSH uptime fallback noted on 2026-06-04: Better Stack's free
heartbeat/cron monitor can be used as a no-upgrade external SSH availability
proxy if direct TCP monitors remain unavailable. Preferred shape is an external
runner, such as GitHub Actions, that tests public TCP reachability to
`stamps.sh:22` and calls the Better Stack heartbeat URL only after the TCP check
passes. This should not run from inside the production Fly app because an
in-platform heartbeat would not prove public internet SSH reachability. This
fallback is stronger than ICMP ping and weaker than a native Better Stack TCP
monitor because it proves the port accepts TCP but does not prove SSH auth or
TUI launch. Do not implement for now; keep it as a deferred free monitoring
option.

Private proof decision: go for owner-controlled production use after the
production runtime deploy records invite gate on, Stripe test mode, Lob live
address validation, Lob live fulfillment, and worker loop health. The owner
explicitly approved using production for real letters while Stripe remains in
test mode. AI agents and engineers must continue to use staging and must not
create production proof orders.

Readiness result:

- Private production proof: go after the production runtime deploy described
  above is verified. Support inbox, backup-owner support access, Stripe access,
  Lob access, Better Stack account, HTTPS uptime monitors, and log-source
  selection are owner-provided green. Remaining operational gaps are accepted
  for the owner-only proof window and must be closed or explicitly accepted
  before public launch.
- Public launch: no-go until the owner proof succeeds, Stripe live mode is
  owner-approved, the invite gate removal is explicitly approved, production
  logs/Fly Log Shipper search proof is recorded, final legal review of public
  terms and privacy is complete or explicitly owner-accepted, and launch support
  coverage is staffed.

#### Missing Support/Admin Surfaces

These are launch blockers or explicit owner-accepted manual-work risks because
support should not touch the production database manually.

- Broader support search for cases without a usable `mail_...` reference.
  Exact `mail_...` lookup exists and has staging acceptance evidence; support
  still needs a safe way to handle customers who provide only approximate time,
  receipt email, and visible terminal status.
- Support-safe order/search view that lists recent orders by redacted reference,
  payment state, mail state, created/paid timestamps, and issue flags without
  letter body, full addresses, checkout URLs, or raw provider IDs.
- Hold/cancel-before-submission command or dashboard action. Support needs a
  way to stop a paid order before provider submission without editing the DB.
- Local refund record command or dashboard action. Stripe can process manual
  refunds, but support needs a redacted local support outcome and eventual
  order/payment state update without DB edits.
- Provider cancellation/reconciliation record. After a Lob cancellation attempt
  or rejected/unknown reconciliation, support needs a local redacted event or
  note path that does not store raw provider URLs/IDs in shared notes.
- Data request workflow. There is no complete self-service or operator-safe
  delete/export/redact path for sent letters, rendered artifacts, address
  snapshots, support tickets, or order/payment records.
- Abuse/manual-review hold. There is no support-safe account/order hold queue
  for abuse, prohibited-mail reports, or legal/provider review.
- Support-safe address-validation detail. Operators need category-level reason
  and next action without printing full entered/normalized addresses by default.

Existing useful operator surfaces:

- `snailmail-admin payments orders detail [--order-id ID|--submission-id ID]`
  for redacted paid order, attempt, artifact, validation, and fulfillment
  evidence once an internal ID is known.
- `snailmail-admin fulfillment submissions list/detail/inspect-provider` for
  fulfillment triage and provider inspection.
- `snailmail-admin fulfillment unknown list|release-retry|mark-failed` for
  provider-reconciled `submission_unknown` handling.
- `snailmail-admin address validations usage` for aggregate validation usage
  without reading full addresses.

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

#### Go/No-Go Checklists

Private production proof go/no-go:

- [x] `support@stamps.sh` mailbox receipt/reply plus owner and backup-owner
  access are verified by an external test email and reply.
- [ ] Owner and backup-owner access is verified for Fly production app,
  Machines, releases, logs, and Fly Managed Postgres backups; Stripe live/test
  payments, Checkout Sessions, webhooks, refunds, disputes, branding, and
  payment methods; Lob live/test letters, Address Verification logs, webhooks,
  billing, and postage/account settings; DNS registrar; GitHub release evidence;
  Better Stack Logs; Better Stack Uptime; support inbox/tool; and incident
  channel.
- [x] The proof mode is owner-only production use with invite gate on, Stripe
  test mode, and real Lob live mail.
- [x] Support-safe `mail_...` lookup exists and has staging acceptance evidence
  without exposing private content in shared notes.
- [x] Support owner, payment owner, fulfillment owner, platform owner, and
  policy/legal escalation owner are named for the proof window.
- [ ] Redaction rules are accepted and every proof note uses only allowed
  evidence.
- [x] Stripe payment issue path, duplicate-charge path, and manual refund path
  are known to the payment owner.
- [x] Fulfillment pause/kill switch, provider inspection, and
  `submission_unknown` recovery path are known to the fulfillment owner.

Public launch go/no-go:

- [ ] `support@stamps.sh` is live, monitored, and has owner backup access.
- [x] Support-safe `mail_...` lookup exists and has staging acceptance evidence.
- [ ] Launch-day operator checklist and first-response templates above are
  accepted by the owner and available during launch.
- [ ] Refund, cancellation, failed/blocked mail, duplicate charge, address
  mistake, deletion, and abuse policies are owner-approved; legal review is
  complete for Privacy/Terms.
- [ ] Stripe live-mode payments, Checkout Sessions, webhooks, refunds,
  disputes, branding, and payment method settings are owner-accessible.
- [ ] Lob live-mode letters, Address Verification logs, webhooks, billing,
  postage/account settings, and provider status are owner-accessible.
- [ ] Production logs are shipped through Better Stack Logs via Fly Log Shipper,
  sampled for redaction, and searchable by time/status/reference without copying
  sensitive data.
- [ ] Better Stack Uptime checks for HTTPS `/healthz`, public web, and SSH TCP
  `23234` alert the owner/operator.
- [ ] Provider submission pause/kill switch, refund path,
  cancel-before-submission path, and `submission_unknown` recovery path are
  available or explicitly accepted as manual owner-risk.
- [ ] Public Support/FAQ/Privacy/Terms/Pricing copy is approved for production
  policy fit, not proof-mode caveats.

#### Owner Decisions Still Required

- Confirm `support@stamps.sh` ownership, tool/inbox, backup owner, response
  window, and escalation channel.
- Complete legal review and final public wording for refund, cancellation,
  duplicate-charge, provider-failure, blocked-mail, user-address-mistake, and
  post-submission best-effort cancellation policy.
- Complete legal review and final public wording for retention/deletion policy
  covering drafts, sent letters, rendered artifacts, addresses, validation
  snapshots, logs, support tickets, payment/order records, and provider
  evidence.
- Complete legal review and final public wording for abuse/high-risk-mail
  policy, including whether blocked mail is refunded, held for manual review,
  refused without refund, or escalated.
- Confirm final pricing/tax/fee posture and Stripe Checkout payment-method
  settings.
- Provision Better Stack Logs/Uptime, verify owner and backup-owner access,
  record 30-day retention or approved exception, and route alerts to the
  incident channel before public launch.
- Decide whether missing support/admin surfaces must be implemented before
  launch or explicitly accepted as manual owner-risk exceptions.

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
