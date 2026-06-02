# Agent Welcome And Role Handoff

Welcome to the project.

We are building an SSH TUI for sending real physical letters through
USPS-compatible fulfillment. The product should feel terminal-native, polished,
and slightly magical, but the system must be serious: it handles private
writing, addresses, payments, and eventually real mail.

Your work is downstream of the principal architecture direction in this repo.
Move with care, keep changes documented, and prefer small correct slices over
large clever rewrites.

## Roles We Are Hiring

The original engineering role briefs below describe ownership boundaries. The
current launch sprint assignments live in `docs/worktree-operating-model.md`;
use that document for the next concrete slice.

### Role 1: Web Checkout Bridge Engineer

Mission:

Build the first first-party web surface: short checkout URLs and branded
payment handoff routes inside `snailmail-api`.

This role owns:

- `CheckoutLink` domain/storage/migration.
- First-party URLs like `https://stamps.sh/pay/{token}`.
- `GET /pay/{token}` redirect behavior.
- Branded success/cancel payment return pages.
- TUI/app read-model support for `short_checkout_url`.
- Token generation, hashing, expiration, redaction, and route safety.
- Web/API tests for checkout bridge behavior.

This role does not own:

- Lob/mail provider submission.
- TUI visual layout beyond the data/read model needed by the TUI team.
- A full marketing site or full account web app in the first slice.

Start by reading:

- `docs/web-checkout-bridge-architecture.md`
- `docs/project-context.md`
- `docs/product-architecture-direction.md`
- `internal/api/server.go`
- `internal/app/checkout.go`
- `internal/app/payment_status.go`
- `internal/storage/store.go`
- `internal/storage/storetest/storetest.go`
- `migrations/0004_payment_intents.sql`
- `migrations/0008_payment_provider_references.sql`

Assignment:

Implement Slice B from `docs/web-checkout-bridge-architecture.md`:

- Add `CheckoutLink` domain/storage/migration.
- Add memory and Postgres storage support with storage contract tests.
- Create/reuse checkout links after hosted Stripe Checkout creation.
- Add `GET /pay/{token}` to `snailmail-api`.
- Return/persist a first-party short checkout URL in the app/TUI payment read
  model.
- Keep raw Stripe URLs as fallback only.
- Update docs and changelog.

Quality bar:

- Tokens are cryptographically random.
- Plaintext tokens are not stored.
- Logs do not contain full tokens or raw Stripe URLs.
- Missing/expired/revoked tokens do not leak letter/user existence.
- Routes include `Cache-Control: no-store`.
- No open redirects.
- Tests cover success, missing token, expired token, completed payment,
  revoked token, duplicate link creation, and storage parity.

### Role 2: Fulfillment Platform Engineer

Mission:

Build the safe fulfillment foundation that turns paid letters into queued and
provider-submitted mail, starting with a fake provider and then Lob test mode.

This role owns:

- Fulfillment domain objects.
- Fulfillment provider interface.
- Fake fulfillment provider.
- Lob provider adapter.
- Fulfillment submission/event storage and migrations.
- `FulfillmentService`.
- `cmd/snailmail-worker` or equivalent worker/service loop.
- `POST /webhooks/lob`.
- Runtime fulfillment config and live-send safety guards.
- Fulfillment status read model for TUI/web surfaces.

This role does not own:

- First-party short checkout URLs.
- TUI visual redesign.
- Public marketing website.
- Real live mail sending by default.

Start by reading:

- `docs/lob-fulfillment-slice-plan.md`
- `docs/project-context.md`
- `docs/product-architecture-direction.md`
- `internal/domain/letter.go`
- `internal/domain/payment.go`
- `internal/render`
- `internal/app/payment_webhook.go`
- `internal/storage/store.go`
- `internal/storage/storetest/storetest.go`
- `migrations/0001_initial.sql`
- `migrations/0003_rendered_artifacts.sql`
- `migrations/0004_payment_intents.sql`
- `migrations/0005_payment_events.sql`

Assignment:

Implement Slice F1 from `docs/lob-fulfillment-slice-plan.md`, then prepare F2:

- Add fulfillment submission/event domain types.
- Add storage methods, memory implementation, Postgres migration,
  Postgres implementation, and store contract tests.
- Add fake fulfillment provider.
- Add `FulfillmentService` queue/submit flow.
- Advance letters safely from `payment_authorized` to `queued` to
  `submitted_to_provider`.
- Make duplicate submissions idempotent.
- Add runtime config shape for future `fake|lob` provider selection.
- Update docs and changelog.

Only after F1 is green:

- Add Lob adapter behind the same provider interface.
- Keep Lob test-mode smoke tests opt-in.
- Do not permit live mail sending without explicit live-send config.

Quality bar:

- No TUI code talks to Lob or fulfillment storage directly.
- Paid state is checked from local trusted storage before fulfillment.
- The rendered artifact ID/hash used for payment is the artifact submitted.
- Duplicate worker runs cannot create duplicate provider mail.
- Failed provider calls do not mark letters as mailed.
- Provider payloads and logs are redacted.
- Tests prove fake provider behavior before Lob is introduced.

### Role 3: Address & Deliverability Engineer

Mission:

Build the address validation and correction boundary that prevents users from
paying for or submitting letters with unresolved, undeliverable, or stale
postal addresses.

This role owns:

- `internal/address` provider boundary.
- Fake address validation provider for deterministic tests.
- Lob address validation adapter.
- Address validation domain/result types.
- Address validation persistence and migrations.
- App service for validating recipient and return addresses.
- Store contract tests for validation storage.
- Runtime address-validation config.
- Documentation for validation status, correction, and test-mode limitations.

This role does not own:

- TUI visual redesign.
- Stripe checkout or payment attempt orchestration.
- Lob letter submission or fulfillment worker retry policy.
- Public marketing website.
- Account web app.

Start by reading:

- `docs/address-deliverability-slice-plan.md`
- `docs/project-context.md`
- `docs/product-architecture-direction.md`
- `docs/lob-fulfillment-slice-plan.md`
- `internal/domain/address.go`
- `internal/domain/contact.go`
- `internal/domain/letter.go`
- `internal/app/compose.go`
- `internal/storage/store.go`
- `internal/storage/storetest/storetest.go`
- `internal/app/lob_fulfillment.go`

External references:

- Lob API docs: `https://docs.lob.com/`
- Lob US Address Verification overview:
  `https://help.lob.com/address-verification/ready-to-start-av/us-av-product-suite`

Assignment:

Implement Slice A1 from `docs/address-deliverability-slice-plan.md`:

- Add an address validation provider interface in `internal/address`.
- Add provider-independent request/result types.
- Add a fake provider with deterministic deliverable, needs-correction,
  undeliverable, and provider-error cases.
- Add `app.AddressValidationService`.
- Add durable validation snapshot storage with memory/Postgres
  implementations and store contract tests.
- Add runtime config shape for `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake|lob`.
- Update docs and changelog.

Only after A1 is green:

- Add the Lob Address Verification provider behind the same interface.
- Treat Lob test-mode as request/shape verification, not proof of real
  deliverability.
- Do not hide address validation inside Lob fulfillment submission.

Quality bar:

- A provider failure never marks an address deliverable.
- Unknown provider statuses fail closed.
- The exact user-entered address and normalized provider result are preserved.
- Full addresses do not appear in logs or errors.
- TUI, checkout, and fulfillment consume app read models/services only.
- Tests cover deliverable, corrected, undeliverable, provider-error, unknown
  status, and memory/Postgres storage parity.

### Role 4: Launch Operations / Trust And Policy Owner

Mission:

Make the product safe to operate in public. This is not a feature-engineering
role. It owns the customer-facing operational promises around support, refunds,
privacy, retention, abuse, incidents, and owner dashboard access.

The product is strange and delightful, but the launch surface handles private
letters, physical addresses, payment, and real mail. Your job is to make sure
the team can answer the practical questions a real customer, provider, or owner
will ask after money changes hands.

This role owns:

- Support mailbox/workflow for `support@stamps.sh` or the owner-approved
  equivalent.
- Refund, cancellation, and failed-mail policy.
- Abuse, spam, harassment, illegal-content, and high-risk-mail policy.
- Privacy, Terms, retention, deletion, and data-access posture.
- Incident/runbook ownership for payment, fulfillment, provider, and data
  handling failures.
- Owner access checklist for Fly, Stripe, Lob, DNS, GitHub, central logs,
  uptime monitoring, and support tooling.
- Public-site policy/copy review for support, FAQ, privacy, terms, pricing,
  and launch expectations.
- Redaction standards for shared run records and support notes.

This role does not own:

- Implementing payment, fulfillment, address validation, TUI, or infrastructure
  code.
- Enabling production resources, live sends, worker loops, DNS, or secrets.
- Deciding product aesthetics or adding professional mail-platform scope.
- Giving legal advice without owner/legal review. When legal review is needed,
  clearly mark it.

Start by reading:

- `docs/product-architecture-direction.md`
- `docs/project-context.md`
- `docs/production-environment-plan.md`
- `docs/fulfillment-live-send-readiness-checklist.md`
- `docs/web-checkout-bridge-architecture.md`
- `docs/address-structured-contract.md`
- `docs/tui-account-manual-qa.md`
- `internal/web/public.go`

First assignment:

- Prepare the launch operations/trust checklist inside existing docs only.
- Confirm the public web support, FAQ, privacy, and terms copy does not promise
  behavior the product cannot currently deliver.
- Define the minimum support workflow for a launch user asking:
  "Did my letter send?", "Can I cancel?", "Can I get a refund?", "What data do
  you store?", "Can you delete my letter?", and "Why was my mail blocked?"
- Define what owner dashboards must be accessible before private production
  proof and before public launch.
- Identify which items need owner/legal review instead of engineering judgment.

Quality bar:

- Do not record secrets, full addresses, letter bodies, checkout tokens, invite
  codes, raw provider IDs, or raw provider URLs in shared docs.
- Policies must be honest about current capability. If receipt delivery,
  cancellation, tracking, deletion, or live-mail support is not implemented,
  say so plainly and route it to a launch decision.
- Prefer narrow launch policies over broad future promises.
- Keep launch operations independent from provider implementation details, but
  know where owners can inspect Fly, Stripe, Lob, DNS, logs, and support state.
- End with a short owner-decision list, not a vague "needs review" note.

## Shared Expectations

This codebase values boring correctness.

- Read the local docs before coding.
- Follow existing package boundaries and test patterns.
- Keep business truth in `domain`, `app`, and `storage`, not in the TUI.
- Prefer app services over direct storage calls from UI/API handlers.
- Add memory and Postgres storage together when extending `storage.Store`.
- Extend the store contract suite for new storage behavior.
- Add migrations for durable state.
- Keep provider integrations behind interfaces.
- Use fake providers for deterministic tests.
- Do not log PII, letter bodies, raw provider URLs, tokens, API keys, or PDF
  bytes.
- Preserve idempotency for payments, checkout links, fulfillment submissions,
  address validation, and webhooks.
- Update `CHANGELOG.md` and `docs/project-context.md` for meaningful changes.

## Coordination Rules

The Web Checkout Bridge Engineer, Fulfillment Platform Engineer, and Address &
Deliverability Engineer should avoid touching the same files casually.

Likely shared files:

- `internal/storage/store.go`
- `internal/storage/memory/store.go`
- `internal/storage/postgres/store.go`
- `internal/storage/storetest/storetest.go`
- `docs/project-context.md`
- `CHANGELOG.md`

If both roles need the storage boundary, coordinate by landing one vertical
slice at a time. Keep interfaces cohesive and avoid naming collisions.

Suggested order:

1. Web Checkout Bridge Engineer lands `CheckoutLink` storage and API route.
2. Fulfillment Platform Engineer lands fulfillment storage and fake provider.
3. Web Checkout Bridge Engineer updates TUI/app payment read model.
4. Fulfillment Platform Engineer adds Lob adapter and webhook route.
5. TUI/UX engineer consumes short checkout URL and fulfillment status read
   models.
6. Address & Deliverability Engineer lands the fake validation foundation.
7. Address & Deliverability Engineer adds Lob verification behind the provider
   interface.
8. TUI/UX engineer consumes validation read models for correction UX.
9. Checkout/Fulfillment paths enforce approved validation snapshots before
   payment and live submission.

## Definition Of Done

A slice is not done because it compiles. A slice is done when:

- The behavior is implemented through the intended architecture boundary.
- Tests cover the important happy path and failure modes.
- Existing tests still pass.
- Docs explain what changed and what remains open.
- Sensitive data handling has been considered.
- The user experience tells the truth about what the backend can do.

This project should feel cool because it is built with taste. It should earn
trust because the irreversible parts are engineered soberly.
