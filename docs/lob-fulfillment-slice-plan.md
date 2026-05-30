# Lob Fulfillment Slice Plan

This document defines the next backend slice for turning paid letters into
provider-ready mail submissions. It is written as implementation guidance for a
new fulfillment-focused engineer.

## Role Context

This slice belongs to the Fulfillment Platform Engineer. The Web Checkout Bridge
Engineer owns first-party short payment URLs and web checkout surfaces. The TUI
UX engineer owns terminal presentation. Fulfillment should expose app services
and read models that both surfaces can use; it should not put provider logic in
the TUI.

## Objective

Move the system from:

```text
paid letter -> payment_authorized -> "ready for mailing queue"
```

to:

```text
paid letter -> queued -> submitted_to_provider -> accepted_by_provider/failed
```

without sending unintended live mail.

The goal is not to make every mailing lifecycle state perfect. The goal is to
create a safe provider boundary, fake provider, Lob adapter, storage model, and
idempotent submission service so the product can perform controlled test-mode
mail submissions and later real submissions.

## Current State

Already exists:

- `domain.Letter` lifecycle states through `payment_authorized`, `queued`,
  `submitted_to_provider`, `accepted_by_provider`, `mailed`, `failed`,
  `cancelled`, and `refunded`.
- `PaymentWebhookService` advances paid letters to `payment_authorized`.
- Rendered PDF artifacts are persisted by ID/hash and tied to payment intents.
- Postgres and memory stores share a storage contract test suite.
- `snailmail-api` exists for Stripe webhooks and can host fulfillment webhooks.
- `.env.local` can hold local provider credentials.

Missing:

- Fulfillment provider interface.
- Fake fulfillment provider.
- Lob adapter.
- Fulfillment submission domain/storage.
- Provider request idempotency.
- Worker/service that submits `payment_authorized` letters.
- Provider webhook ingestion.
- Address validation/correction workflow.
- User-facing detailed fulfillment status.

## External Provider Facts

Use official Lob docs as the source of truth during implementation:

- Lob Letters API:
  https://docs.lob.com/#tag/Letters
- Lob Address Verification:
  https://docs.lob.com/#tag/US-Verifications
- Lob Webhooks:
  https://help.lob.com/print-and-mail/getting-data-and-results/using-webhooks
- Lob API authentication:
  https://docs.lob.com/#section/Authentication

Planning assumptions to verify while coding:

- Test API keys produce digital proofs and do not send physical mail.
- Live API keys create real mail, so all live-mode paths need explicit
  safeguards.
- Lob authenticates with HTTP Basic Auth using the API key as the username and
  an empty password.
- Lob supports request idempotency through an `Idempotency-Key` header.
- Lob webhooks sign raw payloads with `Lob-Signature` and
  `Lob-Signature-Timestamp`.

## Principal Decisions

1. Fulfillment is an application/service boundary, not TUI logic.

   The TUI should ask for status and initiate allowed commands. It should never
   call Lob, read provider payloads, or mutate letter lifecycle directly.

2. Build a fake provider first.

   The fake provider should exercise the same app service and storage path as
   Lob without sending mail. It is how tests prove idempotency, state
   transitions, and recovery behavior.

3. Live Lob submission must be opt-in.

   A configured `LOB_API_KEY` is not enough to send real mail. Require an
   explicit environment guard before live-mode fulfillment can submit mail.

4. Use persisted render artifacts as the fulfillment boundary.

   The artifact the user approved and paid for is the artifact sent to the
   mail provider. Do not re-render in the provider adapter.

5. Provider language stays outside core user-facing domain names.

   The user sends letters. Lob is an implementation detail captured in
   provider references and provider audit records.

## Proposed Config

Add these runtime variables:

```text
SNAILMAIL_FULFILLMENT_PROVIDER=fake|lob
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
LOB_API_KEY=...
LOB_WEBHOOK_SECRET=...
```

Semantics:

- `fake` is the default.
- `lob` requires `LOB_API_KEY`.
- `SNAILMAIL_FULFILLMENT_ENABLED=true` is required before any provider
  submission is attempted by a worker/service.
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` is required before live Lob keys can
  submit physical mail. Test-mode keys can be used without this flag.

Implementation should detect Lob test/live mode from the API key prefix when
possible, but still favor explicit guards.

## Domain Additions

Add fulfillment-specific domain objects rather than overloading
`PaymentIntent`.

### `FulfillmentSubmission`

Represents our attempt to send one paid letter to a mail provider.

Recommended fields:

```text
id
user_id
letter_id
artifact_id
payment_intent_id
idempotency_key
provider                    fake | lob
provider_submission_id
status                      pending | submitted | accepted | mailed | failed | cancelled
failure_code
failure_message
created_at
updated_at
submitted_at
accepted_at
mailed_at
cancelled_at
```

Recommended uniqueness:

- Unique `(user_id, idempotency_key)`.
- Unique `(provider, provider_submission_id)` when provider ID is not empty.
- At most one active non-terminal submission per letter.

### `FulfillmentEvent`

Records provider and internal lifecycle events idempotently.

Recommended fields:

```text
id
submission_id
letter_id
user_id
provider
provider_event_id
provider_submission_id
event_type
from_status
to_status
message
raw_payload_redacted
created_at
```

Provider event IDs should be unique per provider when present.

## Provider Boundary

Create a provider interface under `internal/app` first, or under
`internal/fulfillment` if the package split is done in the same slice.

Suggested interface:

```go
type FulfillmentProvider interface {
    SubmitLetter(ctx context.Context, request FulfillmentRequest) (FulfillmentProviderSubmission, error)
    ParseWebhook(ctx context.Context, payload []byte, headers http.Header) (FulfillmentProviderEvent, error)
}
```

Suggested request:

```go
type FulfillmentRequest struct {
    IdempotencyKey string
    LetterID       domain.LetterID
    UserID         domain.UserID
    FromName       string
    ToName         string
    ToAddress      domain.Address
    Artifact       domain.RenderedArtifact
}
```

The provider adapter should receive a rendered artifact, not raw draft text.

## App Services

### `FulfillmentService`

Owns state transitions and provider submission orchestration.

Suggested methods:

```go
QueuePaidLetter(ctx, letterID) (FulfillmentSubmission, error)
SubmitQueuedLetter(ctx, submissionID) (FulfillmentSubmission, error)
IngestProviderEvent(ctx, event) (FulfillmentSubmission, error)
GetFulfillmentStatus(ctx, letterID) (FulfillmentStatusView, error)
```

Rules:

- Only `payment_authorized` letters can be queued.
- Only queued/pending submissions can be sent to the provider.
- Submission must be idempotent by letter/artifact/payment.
- A failed provider call must not leave the letter looking mailed.
- Provider success should advance the letter through existing lifecycle states
  using `TransitionTo` and `MailEvent`.

### Worker Shape

Near-term can be a command or service method invoked manually in tests:

```text
cmd/snailmail-worker
  - loads env/store/provider
  - finds queued fulfillment submissions
  - submits them one at a time
  - exits or loops depending on config
```

Avoid adding Redis until job semantics need it. A Postgres-backed polling worker
is sufficient for low-volume launch if idempotency is strong.

## Storage Additions

Extend `storage.Store` with methods such as:

```go
CreateFulfillmentSubmission(ctx, submission)
GetFulfillmentSubmission(ctx, id)
GetFulfillmentSubmissionByIdempotencyKey(ctx, userID, key)
GetFulfillmentSubmissionByProviderID(ctx, provider, providerID)
ListFulfillmentSubmissionsByStatus(ctx, statuses, limit)
UpdateFulfillmentSubmissionStatus(ctx, id, status, providerID, failure)
CreateFulfillmentEvent(ctx, event)
GetFulfillmentEventByProviderEventID(ctx, provider, providerEventID)
```

Add:

- Memory implementation.
- Postgres migration.
- Postgres implementation.
- Storage contract tests in `internal/storage/storetest`.

Follow the payment intent/event patterns already in the codebase.

## Lob Adapter Sketch

The Lob adapter should:

- Build a letter create request from the saved recipient and rendered PDF.
- Use provider idempotency headers.
- Use Basic Auth with the Lob API key.
- Keep raw provider responses out of logs.
- Store provider IDs and sanitized request/response metadata.
- Treat test-mode and live-mode differently in logs/guards.

Do not put final request-shape logic in the TUI. The TUI should never know Lob
field names.

Open implementation details to verify while coding:

- Whether to send the PDF as a multipart upload, remote file URL, or HTML/body
  field for the first Lob integration.
- Lob requirements for return address fields, color, double-sided, address
  placement, and PDF dimensions.
- Whether address verification should be a separate pre-payment step or part of
  the first fulfillment-readiness slice.

## Address Validation

Address validation is connected to fulfillment but should not be mixed into
provider submission unless the slice stays small.

Recommended sequencing:

1. Create fulfillment provider boundary and fake/Lob submission path.
2. Add address verification provider/use case.
3. Block payment or final send on unresolved address validation.
4. Add correction UI to the TUI and later web account surfaces.

If Lob address verification is implemented in this slice, keep it behind a
separate `AddressValidationProvider` boundary rather than hiding it inside
`SubmitLetter`.

## Webhook/API Route

Add a route to `snailmail-api`:

```text
POST /webhooks/lob
```

Rules:

- Preserve raw body for signature verification.
- Verify `Lob-Signature` and `Lob-Signature-Timestamp` before parsing business
  meaning.
- Unsupported signed events should return 200 ignored.
- Supported events should be idempotent by provider event ID.
- The webhook should update fulfillment submission state and letter lifecycle,
  not payment state.

Mirror the Stripe webhook discipline: invalid signatures fail, valid but
irrelevant events are calmly ignored, duplicate events are safe.

## Safety Policy

Before live mail can be sent:

- Stripe payment state must be paid/authorized in local storage.
- Letter state must be `payment_authorized` or `queued`.
- Rendered artifact ID/hash must match the payment intent.
- Fulfillment idempotency key must be stable.
- Live sends must require explicit config.
- Logs must redact names, addresses, body content, artifact bytes, and provider
  URLs.
- Failed fulfillment must be visible and recoverable.

No code path should submit physical mail directly from an SSH keypress without
passing through app service state and idempotency checks.

## Testing Plan

Required tests:

- Domain tests for fulfillment status validity and lifecycle mapping.
- App tests for queue/submit/idempotency behavior with a fake provider.
- Storage contract tests for submissions and events.
- API tests for signed Lob webhook ingestion, duplicate events, invalid
  signatures, and unsupported signed events.
- Runtime env tests for `SNAILMAIL_FULFILLMENT_PROVIDER` and safety flags.
- Postgres migration contract test against local Docker Postgres.

Optional live smoke:

```text
SNAILMAIL_LOB_LIVE_SMOKE=true go test ./internal/app -run TestLobProviderLiveSmoke -count=1 -v
```

The live smoke must use Lob test credentials by default and must not send
physical mail unless the explicit live-send flag is set.

## Implementation Slices

Slice F1: fake fulfillment foundation.

- Add domain objects and storage methods.
- Add migration.
- Add fake provider.
- Add `FulfillmentService` queue/submit flow.
- Advance letters from `payment_authorized` to `queued` to
  `submitted_to_provider` using app services.

Slice F2: Lob adapter.

- Add runtime provider selection.
- Add Lob submit implementation.
- Add test-mode live smoke guarded by env.
- Store provider submission IDs and sanitized metadata.

Slice F3: Lob webhooks.

- Add webhook decoder/signature verifier.
- Add `POST /webhooks/lob`.
- Map provider events into fulfillment states.
- Keep duplicate and unsupported events safe.

Slice F4: worker.

- Add `cmd/snailmail-worker`.
- Poll queued submissions.
- Submit with backoff and idempotency.
- Add kill switch behavior.

Slice F5: UX truth.

- Expose fulfillment status read model to TUI.
- Replace "Lob fulfillment is next" copy with real queued/submitted/failed
  states.
- Add admin/dev recovery commands if needed.

## Acceptance Criteria

This slice is done when:

- A paid test letter can be queued and submitted through the fake provider.
- A Lob test-mode submission can be created intentionally with test
  credentials.
- Duplicate submit attempts do not create duplicate provider mail.
- Provider webhooks can update local fulfillment state idempotently.
- Invalid provider webhook signatures fail.
- Unsupported signed provider events return 200 ignored.
- Full focused tests pass, including storage contract tests.
- Docs and changelog are updated.

## Non-Goals

- Full public website.
- Full address correction UX.
- Marketing pages.
- Multi-item cart.
- Real live mail sending by default.
- Refund automation.
- Production object storage migration.

## Open Questions

- Should return address be required before payment, before fulfillment, or both?
- Do we add a separate `orders` concept before fulfillment, or let letters act
  as the order for low-volume launch?
- Should payment capture happen before fulfillment submission or after provider
  acceptance once capture/authorization semantics are fully modeled?
- How much of Lob's status timeline do we expose in the first user-facing TUI?
- Should provider request/response audit storage live in Postgres initially or
  in encrypted object storage before public launch?
