# Address Deliverability Slice Plan

This document defines the first address-validation workstream for `stamps.sh`.
The goal is to prevent users from paying for, or submitting, a physical letter
until recipient and return addresses are validated, corrected, approved, and
auditable.

Address validation is connected to fulfillment, but it is not fulfillment. Keep
it behind its own application boundary so the TUI, checkout, account settings,
and provider adapters can all consume the same truth.

## Principal Decision

Use Lob Address Verification as the first real provider, behind a local
`AddressValidationProvider` interface.

Lob provides US Address Verification, US Autocomplete, and deliverability
metadata. That makes it a practical launch provider because we are already using
Lob for fulfillment, but the domain model must not become Lob-shaped. A user is
approving a postal address; Lob is an implementation detail.

References:

- Lob API docs: `https://docs.lob.com/`
- Lob US Address Verification overview:
  `https://help.lob.com/address-verification/ready-to-start-av/us-av-product-suite`

Important testing note: Lob test API keys validate request shape and can return
documented dummy responses for specific inputs, but they do not perform full
real-world address correction or standardization. Treat test-mode integration
as shape verification, not proof of deliverability quality.

Important cost note: real Lob Address Verification requests are billable usage.
Do not design validation as ambient background behavior. Validation should be a
deliberate workflow step, backed by durable snapshot reuse and usage visibility.

## Ownership

The Address & Deliverability Engineer owns:

- `internal/address` provider boundary.
- Fake address validation provider for deterministic tests.
- Lob address validation adapter.
- Address validation domain/result types.
- App service for recipient and return-address validation.
- Memory and Postgres persistence for validation snapshots.
- Store contract tests for validation storage.
- Runtime config for `fake|lob` address validation provider selection.
- Documentation for validation statuses, correction requirements, and launch
  limitations.

This role does not own:

- TUI visual redesign.
- Payment provider or checkout orchestration.
- Fulfillment worker retries or Lob letter submission.
- Public marketing website or account web app.
- Live-send behavior.

## Product Rules

- The user-entered address and normalized provider result must both be
  preserved.
- The exact address version approved before payment must be the address version
  used for preview, rendering, payment audit, and fulfillment.
- Approved provider-normalized corrections become the canonical mailed address;
  they are not merely support metadata for the originally typed address.
- The TUI should consume app read models and validation outcomes; it must not
  call Lob or parse Lob response objects.
- Undeliverable addresses block payment and fulfillment.
- Ambiguous or corrected addresses require an explicit correction/approval
  decision before payment.
- Return address validation is required before live fulfillment.
- Logs must not contain full addresses.

## Cost And Usage Controls

Lob validation cost is a product and operational constraint, not just an
implementation detail.

- Never call a real address provider from draft autosave, app launch, reconnect,
  terminal resize, preview rendering, account list rendering, or polling.
- Real provider validation should happen only from an explicit user/operator
  action, such as `v validate address`, or from a narrowly scoped server-side
  workflow that is documented as billable.
- Reuse durable validation snapshots for exact user/name/address/country/purpose
  matches instead of revalidating the same input.
- Keep the fake provider as the default for local development, tests, demos, and
  any environment where real deliverability is not being intentionally checked.
- Use `snailmail-admin address validations usage` for validation request
  counts, provider, purpose, result status, and rough Lob cost estimates. Do
  not log full addresses.
- Treat autocomplete as a separate paid product decision. Do not add it as a
  convenience layer unless pricing, rate limits, and UX value are explicitly
  accepted.

## Domain Shape

Introduce a validation result that can represent provider-independent postal
truth:

```text
AddressValidation
  id
  user_id
  purpose                 recipient | return
  input_name
  input_lines
  normalized_name
  normalized_lines
  country
  status                  deliverable | needs_correction | undeliverable | provider_unavailable
  deliverability          provider-shaped raw value, redacted from logs
  correction_required     none | missing_unit | incorrect_unit | unnecessary_unit | standardized | unknown
  approved                true | false
  provider
  provider_reference_id
  provider_raw_status
  confidence_score
  created_at
  updated_at
  approved_at
```

Names are intentionally provisional. Prefer clear domain language over matching
Lob field names. The storage table can keep raw provider metadata in a narrow
JSON or text field only if it is useful for support and redacted carefully.

## Slice A1: Foundation And Fake Provider

Build the provider-independent foundation first.

Tasks:

- Add `internal/address` with an `AddressValidationProvider` interface.
- Add provider-independent request/result structs.
- Add deterministic fake provider responses for deliverable, needs-correction,
  undeliverable, and provider-error cases.
- Add `app.AddressValidationService`.
- Add domain/storage types for persisted validation snapshots.
- Add memory and Postgres storage plus store contract tests.
- Add config shape for `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake|lob`.
- Document status meanings and launch limitations.

Acceptance:

- `go test ./...` passes.
- Memory and Postgres stores share the same contract tests.
- No TUI, checkout, fulfillment worker, or Lob letter submission code calls a
  provider directly.
- Full addresses do not appear in logs or errors.

### A1 Status Semantics

Provider results are mapped into a small local vocabulary before any TUI,
checkout, or fulfillment path sees them:

- `deliverable`: the provider returned a recognized deliverable result and no
  correction is required.
- `needs_correction`: the provider returned a recognized result that may be
  deliverable only after the user reviews and approves the normalized address.
- `undeliverable`: the provider returned a recognized result saying the
  address should not be mailed.
- `provider_unavailable`: the provider failed, returned an unknown status, or
  returned an otherwise unsafe result. This status blocks payment and
  fulfillment until a new validation succeeds.

Correction reasons are provider-independent: `none`, `missing_unit`,
`incorrect_unit`, `unnecessary_unit`, `standardized`, and `unknown`. Unknown
correction metadata must not turn a result into `deliverable`.

The A1 fake provider is deterministic and intended for local/service tests. It
does not prove real USPS deliverability.

## Slice A2: Lob Provider

Add Lob as the first real provider behind the same interface.

Tasks:

- Implement a Lob US verification adapter.
- Support Lob test-mode dummy responses for integration tests.
- Preserve raw provider status only as support metadata, not as domain truth.
- Map Lob deliverability outcomes into provider-independent statuses.
- Add adapter tests with a local test server or fake HTTP transport.
- Add an operator smoke path or documented command for test-mode verification
  if useful.

Initial mapping direction:

```text
deliverable                     -> deliverable
deliverable_missing_unit        -> needs_correction / missing_unit
deliverable_incorrect_unit      -> needs_correction / incorrect_unit
deliverable_unnecessary_unit    -> needs_correction / unnecessary_unit
undeliverable                   -> undeliverable
provider/network error          -> provider_unavailable
```

Acceptance:

- Unknown Lob statuses fail closed into `provider_unavailable` or an explicit
  unhandled status path; they must not silently become deliverable.
- Test-mode behavior is documented as request/shape verification only.
- The adapter can be swapped for another provider without changing TUI or
  checkout code.

### A2 Implementation Notes

The Lob adapter lives behind `internal/address.AddressValidationProvider` and
uses the US verification endpoint. Runtime selection is
`SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake|lob`; `lob` requires `LOB_API_KEY`
and accepts optional `LOB_API_BASE_URL` for local test servers.

Local mapping:

```text
deliverable                  -> deliverable / none
deliverable_missing_unit     -> needs_correction / missing_unit
deliverable_incorrect_unit   -> needs_correction / incorrect_unit
deliverable_unnecessary_unit -> needs_correction / unnecessary_unit
undeliverable                -> undeliverable / unknown
unknown Lob value            -> provider_unavailable / unknown
HTTP/network/provider error  -> provider_unavailable through app snapshot
```

The adapter stores Lob's `deliverability` value as provider metadata while
returning only provider-independent statuses to app callers. HTTP error bodies
are not surfaced in errors because provider payloads can contain address data.

Lob test API keys do not perform full real-world address correction or
standardization. Per Lob's docs, test-mode requests validate required fields and
return meaningful dummy responses only for documented test inputs. Treat local
or operator test-mode checks as request-shape verification, not proof that an
ordinary production address is deliverable.

## Slice A3: Product Gating

Wire validation into the mail flow only after A1/A2 are green.

Tasks:

- Validate recipient address before payment review can create a payment
  attempt.
- Validate return address before live fulfillment can submit.
- Persist validation IDs/snapshots on the letter/order boundary so payment and
  fulfillment agree on the approved address version.
- Expose app read-model fields for TUI correction UI.
- Keep correction UX focused: show the entered address, normalized suggestion,
  reason, and one clear action to accept/edit.

Acceptance:

- A user cannot pay for an undeliverable or unresolved address.
- Fulfillment cannot submit a letter whose approved validation snapshot is
  missing or stale.
- Support/admin can answer which address the user approved.

### A3 Implementation Notes

The app layer now exposes an address-validation gate read model with a local
reason vocabulary: `ok`, `missing`, `stale`, `unapproved`, `undeliverable`, and
`provider_unavailable`. Checkout and fulfillment paths call
`app.AddressValidationService` instead of provider adapters or provider-shaped
responses.

Checkout refuses to create provider payment attempts unless the current
recipient name/address/country exactly matches the latest approved durable
snapshot for that user and purpose. Approved `deliverable` and
`needs_correction` snapshots pass; unapproved corrections, undeliverable
results, provider failures, unknown statuses, missing snapshots, and stale
snapshots all fail closed.

Fulfillment queues require an approved recipient snapshot before creating or
returning a pending submission. Fulfillment submission rechecks the recipient
and also requires the return address to have an approved return snapshot before
provider submission or letter state mutation.

Recipient validation IDs are persisted on `letters` and copied into
`mail_orders` so payment and fulfillment can audit the approved recipient
version. Return-address approval is enforced by matching the account return
address and stored return validation ID against durable return snapshots.

Gate errors include purpose, reason, status, and validation ID only. They do
not include full addresses. The gate view carries entered and normalized
addresses for downstream correction UI.

## Slice A4: TUI Validation Review And Approval

Design the user-facing correction boundary on top of app read models before
activating runtime checkout flows broadly.

Tasks:

- Add a TUI-shaped address validation review model to
  `app.AddressValidationService`.
- Make approval user-scoped at the app-service boundary before exposing
  validation IDs to UI actions.
- Let the SSH TUI review the current recipient address, request validation,
  show normalized correction suggestions, and approve a matching snapshot.
- Keep provider response shapes out of the TUI.
- Keep full addresses out of logs and errors; showing the current entered and
  normalized address in the user's own review screen is allowed.
- Keep validation request submission explicit and cost-aware. Entering preview,
  rendering preview, autosaving, reconnecting, or refreshing status must not
  spend a real Lob validation request.

Acceptance:

- The preview screen does not offer payment review while the current recipient
  address is missing, stale, unapproved, undeliverable, or provider-unavailable.
- Deliverable and corrected snapshots require explicit user approval before the
  user can proceed from preview to payment review.
- Editing the recipient name or address clears the local approval state and
  requires a fresh validation.
- A user cannot approve another user's validation snapshot through the app
  service.

### A4 Implementation Notes

The app layer now exposes `AddressValidationReview`, a TUI-facing read model
derived from the same gate vocabulary used by checkout and fulfillment:
`ready`, `needs_validate`, `needs_review`, `blocked`, and `unknown`, with local
actions such as `validate`, `approve`, and `edit`.

`ApproveAddressValidation` now requires the approving `user_id`. If the
snapshot belongs to another user, the service returns `not found` so the UI
cannot confirm that another user's validation ID exists.

The SSH TUI receives `app.AddressValidationService` and uses it on the preview
screen. `v` validates the current recipient address, `y` approves a deliverable
or corrected snapshot, and `enter review` is available only after the current
recipient input matches an approved snapshot. Undeliverable and provider-
unavailable results fail closed and keep the user on the edit/validation path.
Preview entry and review refreshes read existing snapshots only; the TUI must
not spend a real provider validation unless the user explicitly chooses
`v validate address`.

Runtime checkout service gates remain explicit app-service wiring points. The
TUI blocks payment progression through the app review model; it still does not
call Lob, parse provider payloads, or hide validation inside fulfillment
submission.

## Slice A5: Correction Canonicalization

Approved normalized corrections become the canonical mailed/rendered address.
This is a principal product invariant, not a provider detail.

Design document:

- `docs/address-correction-canonicalization-design.md`

Acceptance for the design slice:

- The flow documents that provider-normalized/corrected results are approved
  as the mailing address, or rejected by editing and revalidating.
- Approval updates the draft/letter input used for preview and rendering
  before payment.
- Payment cannot proceed against an artifact rendered with stale or unapproved
  address text.
- Fulfillment uses the approved canonical address version and must not swap in
  provider-normalized text at submit time.
- Entered and normalized forms remain preserved for audit/support.
- Lob cost control stays explicit: no preview, autosave, reconnect, polling,
  checkout, approval, or fulfillment path may spend a background validation
  request.

### A5 Design Notes

The canonical address for an approved snapshot is the provider-normalized
name/address when present; otherwise it is the entered name/address. Only
approved `deliverable` and `needs_correction` snapshots can produce a canonical
mailing address.

The existing validation snapshot already stores the entered and normalized
forms. Prefer deriving canonical address data from approved snapshots before
adding new storage columns.

### A5 Implementation Notes

The app layer now derives canonical name/address data from approved validation
snapshots. For recipient validations, approved snapshots match gates by that
canonical address instead of the originally entered address. Unapproved
snapshots still match the entered address so the user can approve or edit the
pending validation result.

The TUI applies the canonical recipient name/address to the draft immediately
after approval, saves the draft when draft storage is available, and rerenders
preview from the canonical value before payment review. Passive preview refresh
continues to read existing snapshots only; only explicit validation can call
the provider.

Checkout refuses the originally entered address after a normalized correction
is approved. Payment creation succeeds only when the draft/render input matches
the approved canonical address. The persisted letter, rendered artifact,
payment intent, mail order, and validation ID then describe the same recipient
address version.

Fulfillment rechecks the stored recipient validation ID when one is present and
fails closed if that exact snapshot no longer matches the canonical letter
address. Fulfillment also rerenders the stored letter locally and compares the
hash/page/format against the persisted artifact before provider submission, so
it cannot submit a letter whose current recipient text diverges from the paid
artifact.

## Slice A6: Return-Address Account UX

Return addresses use the same validation/canonicalization boundary as
recipients, but they live at the account level instead of the draft recipient
fields.

Acceptance:

- Users have one first-class account return address with durable storage.
- Account/TUI flows can save the return address without validation, explicitly
  validate it, review provider-normalized corrections, and approve the
  canonical result.
- Approval updates the stored account return address to the approved canonical
  name/address while preserving entered and normalized validation snapshot
  forms for support/audit.
- Passive account rendering, reconnect, autosave, polling, and preview paths do
  not call the provider.
- Fulfillment uses the canonical account return address when available and
  fails closed when its stored validation ID is stale, missing, unapproved,
  undeliverable, provider-unavailable, or mismatched.
- Live-send guards remain unchanged.

### A6 Implementation Notes

The return-address model is one active row per user. `app.ReturnAddressService`
owns the workflow over the existing `AddressValidationService`: save and review
are storage-only, explicit validation is the only provider-spending action, and
approval is user-scoped plus purpose-scoped to `return`.

The SSH Account settings surface now edits that return address directly.
`ctrl+s` saves only, `ctrl+v` validates, and `ctrl+y` approves a matching
snapshot. Single-letter keys remain normal text input inside the return-address
editor so validation cannot be triggered accidentally while typing.

Approved return snapshots derive canonical name/address the same way recipient
snapshots do: provider-normalized data wins when present, otherwise the entered
data is used. The account row stores the canonical return address plus the
validation ID; the snapshot continues to preserve entered and normalized forms.

Fulfillment prefers the user's account return address over provider config,
exact-checks `return_addresses.address_validation_id` when present, and passes
the canonical return address through `FulfillmentRequest`. The Lob fulfillment
adapter uses request-supplied return-address data and keeps its live-send guard
unchanged.

## Slice A7: Address Validation Cost And Usage Observability

Track address-validation usage from persisted snapshots, not provider logs.
One snapshot equals one explicit validation request, including provider errors
and unknown provider statuses that fail closed.

Acceptance:

- Operators can report validation request counts by provider, purpose, local
  status, deliverability, correction, and raw provider status.
- The report exposes Lob request counts and an estimated USD cost from an
  operator-supplied `--lob-unit-cost-cents` value.
- Reports do not include full names or postal address lines.
- The reporting path is read-only and does not construct or call an address
  validation provider.
- Storage parity covers memory and Postgres aggregate behavior.
- Autocomplete remains out of scope unless separately approved as a paid feature
  decision.

### A7 Implementation Notes

`domain.AddressValidationUsageBucket` is a provider-safe aggregate read model.
Memory and Postgres stores implement `ListAddressValidationUsage` by grouping
existing `address_validations` rows; the query deliberately selects only
provider, purpose, status, deliverability, correction, raw status, counts, and
timestamps.

`app.AddressValidationUsageService` turns those buckets into totals and Lob
spend estimates. `snailmail-admin address validations usage` is the operator
surface, with optional time/provider/purpose filters and no provider dependency.
The companion runbook is
`docs/address-validation-usage-observability.md`.

## Slice A8: Saved-Recipient Validation Reuse

Saved recipients should not create hidden validation spend, but they also
should not imply a recipient remains checked after the saved name/address is
edited.

Acceptance:

- Saved contacts can persist an approved recipient validation ID, checked
  timestamp, and hashed fingerprint of the canonical saved name/address.
- A saved contact with reusable metadata displays as checked; saved contacts
  without reusable metadata display as needing a check.
- Saving a recipient after an approved address check stores the canonical
  corrected name/address and attaches the approved validation metadata.
- Editing an existing saved contact clears validation metadata unless a later
  explicit address check is approved and reattached.
- Applying a checked saved recipient hydrates the app validation read model from
  the approved snapshot without calling the provider.
- Applying an unchecked or stale saved recipient requires the normal explicit
  check before payment.
- No autocomplete or background provider calls are introduced.

### A8 Implementation Notes

`domain.Contact` carries recipient-validation metadata:
`address_validation_id`, `address_validation_checked_at`, and
`address_validation_fingerprint`. The fingerprint is a SHA-256 digest over the
user, recipient purpose, canonical name, canonical address lines, and country;
it lets the app reject stale saved metadata without storing or logging another
full address copy.

`app.ContactService` is the only writer that attaches validation metadata. It
loads the approved validation snapshot, requires `recipient` purpose and a
canonical name/address match, then stores the saved contact as the canonical
recipient. Plain edits save through the normal contact path and clear the
metadata.

The SSH TUI shows `checked` / `needs check` in saved-recipient lists and detail
views. Selecting a checked saved recipient calls
`AddressValidationService.ReviewSavedRecipientValidation`, which reads the
durable snapshot and returns the same review model used by preview/checkout; it
does not call Lob.

## Slice A9: Validation Cost Launch Posture

Before live launch, operators need a written cost source and a stop threshold so
address checks cannot quietly drift into surprising paid usage.

Acceptance:

- Document the exact Lob AV unit-cost source and source access date used for the
  pilot estimate.
- Update the usage-report command example with that unit cost.
- Define an internal pilot threshold for too many Lob address checks.
- Record the real Postgres store contract status, or explicitly record that it
  is still blocked by missing `SNAILMAIL_TEST_DATABASE_URL`.
- Keep autocomplete explicitly out of scope.

### A9 Implementation Notes

`docs/address-validation-cost-launch-posture.md` records the launch estimate
source as Lob's public AV pricing page, accessed May 30, 2026. The conservative
default is the Developer monthly US verification overage rate: `$0.050` per
additional request, expressed in the admin command as
`--lob-unit-cost-cents 5`.

The first-pilot threshold is intentionally small: warning above 25 Lob checks
per UTC day, hard stop above 50 per UTC day, hard stop above 100 for the whole
initial pilot, or hard stop above 3 checks per intended pilot mailpiece after
excluding one-time return-address setup checks. Crossing a threshold pauses
pilot traffic and requires investigation for accidental passive validation.

## Non-Goals

- International address validation in the first slice.
- Address autocomplete in the first slice.
- Contact merge/delete behavior.
- Web account address book UI.
- Hiding address validation inside Lob fulfillment submission.

## Quality Bar

- Address validation is treated as a product safety gate, not a convenience
  warning.
- Provider failures fail safe. They do not mark an address deliverable.
- Tests cover deliverable, corrected, undeliverable, provider-error, unknown
  provider status, and storage parity.
- Documentation states clearly what test-mode does and does not prove.
- Tests or manual QA cover that preview/refresh/autosave paths do not call the
  real provider without an explicit validation action.
- The user experience tells the truth: if we have not verified an address, the
  UI must not imply that it is verified.
