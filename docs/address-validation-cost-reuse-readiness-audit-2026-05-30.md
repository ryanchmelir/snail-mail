# Address Validation Cost/Reuse Readiness Audit

Date: 2026-05-30
Baseline: `main` at `108cf05`
Scope: address-validation cost, saved-recipient reuse, return-address posture,
provider-call paths, cache/staleness rules, and preconditions for switching
staging/production address validation from `fake` to `lob`.

This audit does not approve live sends, does not enable autocomplete, and does
not relax fulfillment gates.

## Conclusion

Address validation cost/reuse posture is ready for a controlled Lob validation
pilot, provided the pre-switch checklist below is completed in the target
environment.

The current code keeps Lob Address Verification calls behind explicit user
actions, reuses durable snapshots for checkout/fulfillment gates, reuses checked
saved-recipient metadata without provider calls, and keeps return-address
validation on an explicit save/check/use flow. I did not find a provider-call
path that would spend Lob AV requests from autosave, reconnect, passive preview,
account rendering, checkout, fulfillment, polling, saved-recipient reuse, or the
usage-report command.

The remaining standalone verification follow-up is still the real Postgres
store contract with `SNAILMAIL_TEST_DATABASE_URL`; it was not available in the
local shell during the prior cost posture slice.

## Saved-Recipient Reuse

Satisfied by current main:

- `domain.Contact` stores `address_validation_id`,
  `address_validation_checked_at`, and `address_validation_fingerprint`.
- `domain.Contact.HasReusableRecipientAddressValidation` requires the saved
  validation ID, checked timestamp, and fingerprint to match the current saved
  canonical contact name/address.
- `ContactService.AttachApprovedAddressValidation` loads the validation
  snapshot, requires the same user, `recipient` purpose, approved canonical
  deliverable/needs-correction status, and a canonical match before updating the
  saved contact.
- `ContactService.SaveContact` without `AddressValidationID` saves ordinary
  edits with no validation metadata, so editing a saved recipient clears the
  checked state.
- The TUI tracks `activeContact` when a saved recipient is applied. If the user
  checks and approves that same recipient in Preview, it calls
  `ContactService.AttachApprovedAddressValidation`, refreshes contacts, and
  stores the approved canonical address plus validation metadata.
- Future use of a checked saved recipient calls
  `AddressValidationService.ReviewSavedRecipientValidation`, which reads
  durable storage and never calls the provider.
- Saved-recipient list/detail labels are derived from stored metadata:
  `checked` when reusable metadata matches, otherwise `needs check`.

Staleness rules:

- Any manual recipient edit clears the active contact and recipient validation
  state.
- Any saved-contact edit through `SaveContact` without an approved validation ID
  clears contact validation metadata.
- If a contact has a validation ID but its fingerprint no longer matches the
  saved canonical contact, `ReviewSavedRecipientValidation` returns a stale
  review instead of treating it as checked.
- If the snapshot exists but no longer matches the current contact name/address,
  `CheckApprovedAddressValidation` returns stale and the normal explicit check
  path is required.

## Return-Address Posture

Satisfied by current main:

- Return address is a first-class account row with canonical name/address,
  country, receipt email, and `address_validation_id`.
- `ReturnAddressService.SaveReturnAddress` is storage-only and clears
  validation metadata on normal edits.
- `ReturnAddressService.ValidateReturnAddressForReview` is the explicit
  provider-spending check path.
- `ReturnAddressService.ApproveReturnAddressValidationForReview` requires same
  user, `return` purpose, current input match, approved status, and canonical
  address derivation before writing the canonical return address and validation
  ID back to the account row.
- Passive return-address review uses `CheckApprovedAddressValidation` or
  `CheckApprovedAddress`; it does not call the provider.
- Fulfillment prefers the account return address and exact-checks its stored
  validation ID when present. Missing, stale, unapproved, undeliverable, or
  provider-unavailable return snapshots fail closed before provider submission.

Staleness rules:

- Saving or editing return address clears the validation ID.
- Approval applies the canonical provider-normalized return address when
  available.
- Fulfillment rechecks the account row against the approved snapshot at submit
  time.

## Provider-Call Paths

Provider-spending paths when `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob`:

- Preview recipient: TUI `v check address` calls
  `AddressValidationService.ValidateAddressForReview`.
- Account return address: TUI `ctrl+v check address` calls
  `ReturnAddressService.ValidateReturnAddressForReview`, which calls
  `AddressValidationService.ValidateAddressForReview`.
- Direct app/test/operator callers of `ValidateRecipientAddress`,
  `ValidateReturnAddress`, or `ValidateAddress` spend one provider request per
  call.

Non-spending paths confirmed:

- TUI preview entry, rendering, navigation, autosave, reconnect, and passive
  refresh use review/gate reads only.
- Checkout calls `CheckAndRequireApprovedAddress` or
  `CheckAndRequireApprovedAddressValidation`; it does not validate.
- Fulfillment calls check/require methods for recipient and return addresses; it
  does not validate.
- Saved-recipient checked-state reuse calls
  `ReviewSavedRecipientValidation`; it does not validate.
- Account address-book rendering and saved-recipient detail rendering read
  contact metadata only.
- Return-address save and passive review do not validate.
- `snailmail-admin address validations usage` aggregates stored snapshots only.
- Lob fulfillment submission does not hide or perform address validation.

No autocomplete path exists in this codebase and autocomplete remains out of
scope.

## Cache/Reuse Rules

Durable validation snapshots are the source of truth:

- One explicit provider check creates one `address_validations` snapshot,
  including provider-error and unknown-status outcomes.
- Approved recipient/return snapshots can be reused only when user, purpose,
  country, canonical name, and canonical address match the current input.
- Unapproved snapshots can appear in review state but cannot be used for payment
  or fulfillment.
- Provider failures and unknown statuses persist as
  `provider_unavailable`/unknown correction and fail closed.
- Saved-recipient reuse adds a contact-level fingerprint guard over the approved
  validation ID so edited contacts do not silently retain checked state.
- Return-address reuse uses the account row's stored validation ID and exact
  app-layer gate checks.
- Usage/cost reporting reads snapshots and never creates snapshots.

## Switch Checklist For `fake` To `lob`

Before staging or production sets
`SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob`, all of the following must be true:

- `LOB_API_KEY` is present in the target secret manager and is the intended Lob
  key for that environment.
- `LOB_API_BASE_URL` is unset for real Lob or intentionally set only for a fake
  local test server during tests.
- `SNAILMAIL_STORAGE=postgres` is configured for any shared target environment;
  memory storage is acceptable only for local demos/tests.
- All migrations through the current address/contact validation metadata schema
  have run successfully. If multiple workstreams introduced the same migration
  number, integration has renumbered them before deployment.
- The real Postgres store contract has passed with `SNAILMAIL_TEST_DATABASE_URL`
  against the target-compatible schema.
- `snailmail-admin address validations usage` is runnable against the target
  store, and operators know to use `--lob-unit-cost-cents 5` unless an
  account-specific Lob rate is recorded.
- The launch threshold from
  `docs/address-validation-cost-launch-posture.md` is accepted: warn above
  25 Lob checks/day; hard stop above 50/day, above 100 total initial-pilot
  checks, or above 3 checks per intended pilot mailpiece after excluding
  one-time return-address setup.
- TUI manual QA covers:
  - unchecked saved recipient shows `needs check`;
  - applying it, checking, approving, and returning to the address book changes
    it to `checked`;
  - using the checked saved recipient does not increment provider calls;
  - editing the saved recipient changes it back to `needs check`;
  - return-address save/check/use flow preserves explicit validation only.
- Checkout still rejects missing, stale, unapproved, undeliverable, or
  provider-unavailable recipient validation.
- Fulfillment still rejects missing, stale, unapproved, undeliverable, or
  provider-unavailable recipient and return validation.
- Live-send guard remains disabled until the separate fulfillment live-send
  approval process is complete.
- Autocomplete remains disabled/out of scope.

## Residual Risks

- The real Postgres contract remains pending until a real
  `SNAILMAIL_TEST_DATABASE_URL` is available.
- Switching to Lob in a shared environment before the usage command and pilot
  thresholds are operational would make surprise spend harder to detect.
- Direct internal calls to `ValidateAddress` are intentionally provider-spending;
  new callers must be reviewed to ensure they are explicit user/operator
  actions.
- The saved-recipient and return-address checked labels are read-model truth,
  not provider freshness. They mean "approved matching snapshot exists," not
  "Lob rechecked this address today."
