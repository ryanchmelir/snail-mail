# Address Correction Canonicalization Design

> Product correction, 2026-05-31: this document records the original strict
> canonicalization decision. The next implementation direction is revised in
> [Address Validation Minimal-Keystroke UX Redesign](address-validation-minimal-keystroke-ux-redesign.md).
> The revised direction keeps validation evidence mandatory, but no longer
> treats provider-normalized text as something users must accept for every
> deliverable/cosmetic change.

This document defines the design boundary for approved address corrections.
It is intentionally design-first: no schema or runtime behavior changes are
made in this slice.

## Principal Decision

Approved normalized provider results become the canonical mailed address.

The core invariant is:

```text
approved canonical recipient address
  == preview address
  == rendered artifact address
  == pricing input
  == payment audit address
  == fulfillment recipient address
```

Approval is not merely confirmation that the originally typed address is good
enough. If the provider returns a normalized or corrected address and the user
approves it, the application must use that approved normalized address for the
letter that gets previewed, paid for, rendered, audited, and fulfilled.

## Terms

- Entered address: the name and address exactly supplied by the user before
  validation.
- Provider normalized address: the provider-independent normalized name and
  address returned by the validation provider.
- Canonical approved address: the name and address the user explicitly
  approves for mailing.
- Render input: the draft or letter data used to build the preview, quote, PDF
  artifact, artifact hash, letter, payment attempt, and fulfillment request.

For an approved validation snapshot, the canonical approved address is:

```text
normalized provider name/address fields, when present and approved
else entered name/address fields, when no normalized result exists
```

This fallback is field-by-field: a provider may return a normalized address
without changing the recipient name.

Undeliverable and provider-unavailable snapshots never produce a canonical
mailing address.

## User Flow

1. The user enters a recipient name and address in the TUI.
2. Preview entry and preview refresh may read existing validation snapshots,
   but must not call a real provider.
3. The user explicitly chooses `v validate address`.
4. The app service either reuses an exact durable validation snapshot or, when
   no reusable snapshot exists, calls the configured provider and stores a new
   snapshot.
5. If the provider returns `deliverable` with no normalized address, the user
   may approve the entered address.
6. If the provider returns a normalized or corrected address, the TUI shows the
   entered address and the normalized candidate. The user either approves the
   normalized candidate or edits the address and validates again.
7. Approval is user-scoped. The app service refuses cross-user validation IDs
   without revealing that another user's snapshot exists.
8. On approval, the app updates the draft recipient input to the canonical
   approved name/address before rendering the payment preview.
9. The preview, page count, price, artifact bytes, artifact hash, letter,
   payment attempt, and mail order are created from the canonical approved
   address.
10. Any later edit to recipient name or address clears the local approval state
    and requires validation/approval again before payment can proceed.

The correction approval path has no hidden provider call. Approval transforms
the local draft from entered address to canonical approved address using the
already-persisted snapshot.

## App Invariants

- A payment attempt must not be created from a draft whose recipient address is
  missing, stale, unapproved, undeliverable, provider-unavailable, or rendered
  from non-canonical address text.
- The address gate must compare the current render input with the approved
  canonical address, not only with the original entered address stored on the
  validation snapshot.
- A rendered artifact is valid for payment only if its recipient address text
  matches the approved canonical address version associated with the payment.
- Fulfillment must use the letter recipient address that was rendered and paid
  for, and that address must match the approved canonical address for the
  stored recipient validation ID.
- The user-entered and provider-normalized forms remain durable audit data.
  Support must be able to answer what the user typed, what the provider
  returned, what the user approved, and what was mailed.
- Full addresses may appear in the user's own review/approval UI and in stored
  domain snapshots. They must not appear in logs or error strings.

## Data Boundary

The existing `AddressValidation` snapshot already preserves entered and
normalized forms. The implementation slice should prefer deriving the
canonical address from an approved snapshot before adding columns.

Expected app helper shape:

```text
ApprovedCanonicalAddress(validation)
  requires validation.approved
  requires deliverable or needs_correction status
  returns normalized name/address when present
  otherwise returns entered name/address
```

Letters, rendered artifacts, payment attempts, mail orders, and fulfillment
submissions should store/use the canonical approved address as their recipient
address. The validation snapshot ID links that canonical address back to the
entered and normalized audit forms.

If audit or support needs later require explicit canonical fields on
`address_validations`, add them in a separate migration. That migration should
not replace the entered or normalized fields.

## TUI Contract

- `ReviewAddressValidation` is read-only and may be called on preview entry.
- `ValidateAddressForReview` is the explicit validation path. It is billable
  only when no reusable durable snapshot exists and the app calls the real
  provider.
- `ApproveAddressValidationForReview` approves the selected snapshot and
  returns the canonical approved address candidate.
- After approval, the TUI updates the draft recipient fields to the canonical
  approved address and rerenders preview from those values.
- If the canonicalized address changes wrapping, page count, price, bytes, or
  hash, the preview must show the updated result before payment review.
- The footer should continue to advertise validation/approval actions only
  when those actions are valid for the current draft input.

## Checkout Contract

Checkout must render from the canonical approved address. The safe sequence is:

1. Check the current draft input against the approved canonical validation
   view.
2. Build the preview/quote/render artifact from that canonical input.
3. Persist the letter with the canonical recipient address and approved
   recipient validation ID.
4. Persist the payment/mail-order audit records with the same artifact hash and
   validation ID.

If the draft input changes between validation approval and checkout creation,
the gate fails closed as stale and no provider payment attempt is created.

## Fulfillment Contract

Fulfillment must treat the letter recipient address as canonical. Before
submission it should verify:

- the letter has a recipient validation ID;
- the validation belongs to the same user and recipient purpose;
- the validation is approved and deliverable or needs-correction;
- the validation's approved canonical address matches the letter recipient
  name/address;
- the letter artifact/payment boundary already used that same canonical
  address.

Fulfillment should not substitute provider-normalized text at submit time. That
would create a mailed address different from the paid artifact.

## Cost Controls

Canonicalization must not weaken the cost contract:

- Preview entry, preview rendering, draft autosave, reconnect, terminal resize,
  account list rendering, status polling, approval, checkout creation, and
  fulfillment submission must not call a real address provider.
- Only an explicit validation action, such as `v validate address`, may spend a
  real provider request in the TUI.
- Validation actions should reuse exact durable snapshots when available.
- If the user edits after approval, the app must fail closed and ask for a new
  explicit validation action instead of background revalidating.

## Implementation Status

The recipient canonicalization implementation landed after this design. It now
includes:

- an app/domain helper for deriving approved canonical address data from a
  validation snapshot;
- read-model fields for canonical approved name/address;
- TUI approval behavior that updates the draft to the canonical address before
  payment review;
- checkout gates that match current render input against canonical approved
  address data;
- fulfillment gates that validate the stored recipient validation ID against
  the canonical letter recipient address;
- tests proving corrected approval changes preview/render/payment inputs,
  payment fails against stale artifacts, fulfillment uses the canonical
  address, audit preserves entered and normalized forms, and no non-explicit
  path calls the provider.

Return-address/account canonicalization remains future work and should use the
same invariants once that UX exists.
