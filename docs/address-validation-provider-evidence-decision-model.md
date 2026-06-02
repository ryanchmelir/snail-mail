# Address Validation Provider-Evidence Decision Model

Date: 2026-05-31
Status: design/app-contract slice; no TUI implementation in this slice.

This document defines the provider-evidence-backed validation decision model
needed for the minimal-keystroke address UX. It intentionally does not classify
provider corrections with raw string-diff heuristics such as "only
capitalization changed" or "ZIP+4 seems cosmetic." String equality remains
valid for stale-snapshot fingerprint checks, but not for deciding whether a
provider correction is safe to auto-continue.

The goal is to let `tab` mean "continue" while preserving the physical-mail
safety boundary:

- auto-continue when provider evidence proves there is no user decision;
- ask for a user choice when provider evidence says the address is deliverable
  only with risk, missing/invalid secondary information, or a material
  correction;
- block undeliverable addresses;
- block provider-unavailable or unknown evidence states.

## Source Material

Primary sources reviewed:

- Lob API docs for US Verifications:
  `https://docs.lob.com/#tag/US-Verifications`
- Lob AV best practices:
  `https://help.lob.com/address-verification/av-best-practices`
- USPS PostalPro DPV:
  `https://postalpro.usps.com/address-quality/dpv`
- USPS Web Tools Address Information API guide:
  `https://www.usps.com/business/web-tools-apis/address-information-api.pdf`

Relevant provider facts:

- Lob US Verification returns `deliverability`, `valid_address`,
  `components`, `deliverability_analysis`, and `lob_confidence_score`.
- Lob `deliverability` is a summary. Detailed decisions should inspect
  `deliverability_analysis` and components instead of treating normalized text
  as the decision boundary.
- Lob test keys validate request shape and return documented fixture responses
  for specific values. Test mode is provider-visible integration evidence; it
  is not proof of arbitrary real-world deliverability.
- USPS DPV is delivery-point validation. PostalPro describes DPV as confirming
  whether a ZIP+4-coded address is represented in the USPS delivery file and
  identifying issues that may hinder delivery.
- USPS Web Tools defines DPV confirmation values: `Y` means primary and, when
  present, secondary numbers confirmed; `D` means primary confirmed but
  secondary missing; `S` means primary confirmed but supplied secondary not
  confirmed; `N` means DPV did not confirm.
- USPS DPV footnotes include `AA` for ZIP+4 match and `BB` for all components
  matching DPV. Problem signals include missing or invalid secondary,
  missing/invalid primary, missing/invalid PO/RR/HC box, and other delivery
  caveats.
- Lob best practices note that `dpv_active=N` indicates return-to-sender risk
  even when an address is otherwise deliverable.
- `lob_confidence_score` is Lob's historical delivery-likelihood signal. It is
  useful risk evidence, but not a substitute for DPV delivery-point evidence.

## Provider-Independent Evidence Shape

Provider adapters should map provider payloads into a provider-independent
evidence object before app services decide what the user sees:

```text
AddressValidationEvidence
  provider
  provider_reference_id
  provider_mode                 live | test | unknown
  provider_fixture              true | false
  country
  deliverability                provider-independent summary
  provider_deliverability       raw provider value, redacted from logs
  valid_address                 true | false | unknown
  normalized_name
  normalized_address
  components
    primary_number_present      true | false | unknown
    primary_number_changed      provider-evidence value, not string diff
    street_name_changed         provider-evidence value, not string diff
    city_changed                conservative structured-output guardrail
    state_changed               conservative structured-output guardrail
    five_digit_zip_changed      conservative structured-output guardrail
    zip_plus_4_added            safe-standardization evidence when DPV is full
    country_changed             conservative structured-output guardrail
    secondary_present           true | false | unknown
    secondary_required          true | false | unknown
    secondary_valid             true | false | unknown
    pmb_required                true | false | unknown
    pmb_present                 true | false | unknown
    po_box_or_rr_box_required   true | false | unknown
    po_box_or_rr_box_valid      true | false | unknown
    address_type                residential | commercial | po_box | rural_route | military | general_delivery | unique | unknown
    record_type                 street | highrise | po_box | rural_route | unknown
    zip_code_type               standard | po_box | unique | military | unknown
    default_building_address    true | false | unknown
  delivery_point
    dpv_confirmation            Y | D | S | N | blank | unknown
    dpv_footnotes               set of normalized two-character codes
    dpv_active                  Y | N | unknown
    dpv_vacant                  Y | N | unknown
    dpv_cmra                    Y | N | unknown
    dpv_throwback               Y | N | unknown
    dpv_no_secure_location      Y | N | unknown
    dpv_door_not_accessible     Y | N | unknown
    ews_match                   true | false | unknown
    suite_return_code
    lacs_indicator
    lacs_return_code
  confidence
    score                       0..100 | unknown
    level                       high | medium | low | unknown
```

The Lob adapter should source these fields from:

- `deliverability`;
- `valid_address`;
- `components`, especially primary, street, secondary, PMB, city/state/ZIP,
  ZIP+4, address type, record type, ZIP type, and default-building fields;
- `deliverability_analysis`, especially DPV confirmation, DPV footnotes,
  active/vacant/CMRA/throwback/non-delivery/no-secure-location/door flags,
  EWS, LACS, and suite return fields;
- `lob_confidence_score`.

Provider-specific raw payloads may be retained only as redacted support/audit
metadata. The TUI, checkout, fulfillment, and saved-recipient surfaces must
consume app-level evidence/decision read models, not Lob response objects.

## Decision Vocabulary

```text
ValidationDecision
  outcome:
    auto_continue
    needs_user_choice
    block_undeliverable
    block_provider_unavailable
  correction_class:
    none
    safe_standardization
    material_correction
    material_risk
    undeliverable
    provider_unavailable
  approval_kind:
    auto_entered
    auto_standardized
    user_selected_provider
    user_kept_entered
    blocked
  selected_mailing_address
  selected_mailing_name
  selected_address_source:
    entered
    provider_normalized
    user_edited
  reasons:
    stable provider-independent reason codes
  evidence_version
```

Outcome meanings:

- `auto_continue`: the app may approve validation evidence and continue without
  an extra keypress.
- `needs_user_choice`: the user must choose provider suggestion, keep entered
  address where policy allows, or edit/revalidate.
- `block_undeliverable`: the provider has recognized evidence that the address
  should not be mailed.
- `block_provider_unavailable`: the provider failed, returned unknown status,
  or did not provide enough evidence to prove a safe path.

For launch, `user_kept_entered` should be allowed only when provider evidence
still proves the selected entered address is mailable. It must not be offered
for missing unit, invalid secondary, missing/invalid primary number, invalid
PO/RR/HC box, inactive/vacant high-risk states, or provider-unavailable states
unless the principal explicitly changes launch risk posture.

## Safe Standardization

Safe standardization is provider-evidence-backed, not string-diff-backed.

An address can be classified as `auto_continue` with
`safe_standardization` only when all of these are true:

- `deliverability=deliverable`;
- `valid_address` is not explicitly false;
- DPV confirms the delivery point: `dpv_confirmation=Y`;
- DPV footnotes include the equivalent of `AA` and `BB`;
- DPV footnotes do not include problem codes such as missing/invalid primary,
  missing/invalid secondary, missing/invalid PO/RR/HC box, CMRA missing PMB, or
  phantom/non-delivery route signals;
- no provider evidence says secondary information is required and missing;
- no provider evidence says supplied secondary information is invalid;
- no provider evidence says the result is a default building address requiring
  more information;
- `dpv_active` is not `N`;
- `dpv_vacant` is not `Y`;
- `ews_match` is not true;
- `lob_confidence_score.level` is either absent/unknown or high.

Allowed safe-standardization examples, only when the evidence above is true:

- casing or punctuation normalization;
- USPS suffix/directional abbreviation;
- ZIP+4 addition;
- preferred city/state/last-line standardization;
- delivery-line formatting that does not change the DPV-confirmed delivery
  point;
- unnecessary secondary information when Lob/DPV still provides a full
  delivery-point match and no risk footnote.

For minimal-keystroke UX, `auto_continue` means the selected mailing address is
the provider-normalized mailing address when one is present. The entered form
remains preserved on the validation snapshot for audit/support, but preview,
rendering, pricing/payment audit, saved reusable fingerprints, and fulfillment
must all use the selected provider-normalized canonical address. TUI should
read `approval_kind=auto_standardized`,
`selected_address_source=provider_normalized`, and the app review model's
canonical address; it should not decide materiality from raw text differences.

Component comparison is only a conservative guardrail after Lob/DPV evidence
has been mapped. If Lob returns full deliverability evidence but the normalized
structured output changes the primary number, street name, street suffix, city,
state, five-digit ZIP, or country without a provider status/DPV signal already
making the implication clear, the classifier fails closed into
`needs_user_choice`. USPS suffix abbreviation such as `STREET` to `ST` remains
safe standardization; a suffix meaning change such as `ST` to `AVE` does not.
ZIP+4 addition with the same five-digit ZIP remains safe standardization when
DPV confirms the delivery point.

## Material Correction Or Risk

`needs_user_choice` is required when the provider says the address might be
deliverable, but the user must resolve a material delivery-point issue or
explicit risk.

Examples:

- Lob `deliverable_missing_unit`.
- Lob `deliverable_incorrect_unit`.
- DPV confirmation `D` or `S`.
- DPV footnotes such as `N1`, `CC`, Lob `C1`, `R1`, or other signals that
  secondary/PMB information is missing, invalid, or required.
- USPS/API footnotes indicating missing secondary, incorrect secondary,
  insufficient/incorrect address data, component changed to achieve a match,
  street name changed to achieve a match, or better address exists.
- `default_building_address=true`.
- `dpv_active=N`, `dpv_vacant=Y`, no-secure-location, door-not-accessible, or
  other provider risk flags that make successful delivery materially uncertain.
- `lob_confidence_score.level` low or medium when DPV otherwise says
  deliverable. This should be a user-choice/risk decision, not a hard
  undeliverable block by itself.

`deliverable_unnecessary_unit` can auto-continue only if the provider also
proves a full DPV delivery-point match and no risk/problem footnotes. Otherwise
it stays in `needs_user_choice`.

## Hard Blocks

`block_undeliverable`:

- Lob `deliverability=undeliverable`;
- DPV confirmation `N`;
- missing/invalid primary number;
- missing/invalid PO/RR/HC box where that box is the delivery point;
- Lob/DPV phantom route or non-delivery route signals;
- provider evidence says no deliverable address was found.

`block_provider_unavailable`:

- network/API/provider error;
- unknown `deliverability`;
- unknown or malformed DPV confirmation;
- missing required provider evidence for a non-test live result;
- Lob test-key response that is not one of the documented fixture responses and
  therefore does not prove request/status handling for the intended branch;
- contradictory provider evidence where the app cannot pick a safe result;
- provider status is recognized as delivery risk but no app mapping exists yet.

Fail closed: an unknown status or unmapped evidence must never auto-continue.

## Proposed Storage Shape

Prefer a first-class approval record rather than overloading the validation
snapshot:

```text
address_validations
  existing fields...
  evidence_version
  provider_mode
  provider_fixture
  valid_address
  provider_evidence_json      redacted provider-independent evidence only
  evidence_hash

address_validation_approvals
  id
  validation_id
  user_id
  purpose
  decision_outcome
  correction_class
  approval_kind
  selected_name
  selected_address_lines
  selected_country
  selected_address_fingerprint
  selected_address_source
  reason_codes_json
  evidence_version
  evidence_hash
  created_at
```

Saved recipient metadata should move from "approved validation ID only" toward
"approved validation approval ID plus selected fingerprint":

```text
contacts
  address_validation_approval_id
  address_validation_id
  address_validation_checked_at
  address_validation_fingerprint
```

Return addresses should store the approval ID and selected fingerprint in the
same spirit.

The existing entered and provider-normalized forms remain immutable support
evidence. The selected mailing address is the address used for preview,
rendered artifact, payment audit, and fulfillment.

The app review model exposes `saved_record_update_policy` so TUI does not
classify address materiality:

- `metadata_only`: the saved record/profile already equals the selected
  canonical address; attaching the approval should only enrich validation
  metadata.
- `safe_standardization`: the same saved record/profile was used unchanged,
  Lob/DPV evidence produced `auto_continue`/`safe_standardization`, and the app
  may silently update the saved record/profile to the selected
  provider-normalized canonical address while storing approval metadata.
- `user_choice_required`: material correction or risk evidence requires an
  explicit visible user choice; saved records/profiles must not be silently
  overwritten.
- `blocked`: undeliverable or provider-unavailable decisions cannot be used for
  saved-record enrichment.
- `none`: no reusable approval exists yet.

Support/operator lookup should use the app-level redacted support summary, not
raw address fields. The summary may expose safe labels such as `checked`,
`standardized_for_mailing`, `updated_for_this_letter`, `needs_user_choice`,
`undeliverable`, `provider_unavailable`, `stale_mismatch`, or `missing`; it may
include provider name, provider mode, decision outcome, correction class,
approval kind, selected source, and reason codes. It must not include full
entered or provider-normalized address lines by default.

## Checkout And Fulfillment Gates

Checkout may proceed only when:

- a current approval exists for the current user and purpose;
- the approval outcome is `auto_continue` or an explicit accepted
  `needs_user_choice` path;
- the selected mailing address fingerprint exactly matches the draft/letter
  address that will be rendered;
- the selected address is the address rendered in the preview and artifact;
- the underlying validation snapshot has not been superseded by edits;
- provider-unavailable and undeliverable outcomes are blocked.

Fulfillment may submit only when:

- the paid order's selected recipient and return-address approval IDs are
  present;
- approval fingerprints match the artifact/payment audit address versions;
- selected address equals the address supplied to the fulfillment provider;
- the approval kind is allowed under the current launch policy;
- live-send guards and Lob strictness posture still pass.

If the artifact address and selected approval address diverge, fulfillment must
fail closed even when a validation snapshot exists.

## Repeated Tab And Reuse Test Plan

Unit decision tests:

- `deliverable`, DPV `Y`, footnotes `AA`/`BB`, active, not vacant,
  high/unknown confidence -> `auto_continue` / `safe_standardization`.
- Same evidence with provider uppercase/ZIP+4 only -> `auto_continue`; selected
  mailing address is the provider-normalized canonical form.
- Provider-normalized primary number, street name, city, state, five-digit ZIP,
  or country differs from entered structured fields without an explanatory
  Lob/DPV status -> `needs_user_choice` and never auto-continue.
- `deliverable_unnecessary_unit` plus full DPV match and no risk footnotes ->
  `auto_continue` / `safe_standardization`.
- `deliverable_missing_unit`, DPV `D`, or footnote `N1` ->
  `needs_user_choice` / `material_correction`.
- `deliverable_incorrect_unit`, DPV `S`, or footnote `CC`/`C1` ->
  `needs_user_choice` / `material_correction`.
- `dpv_active=N`, `dpv_vacant=Y`, EWS, low confidence, or CMRA missing PMB ->
  `needs_user_choice` / `material_risk` unless launch policy makes it a block.
- `undeliverable`, DPV `N`, missing/invalid primary, invalid box, R7 ->
  `block_undeliverable`.
- provider error, unknown `deliverability`, unknown DPV confirmation, malformed
  evidence, or non-fixture test-key response -> `block_provider_unavailable`.

Storage/app contract tests:

- Creating an auto decision writes exactly one validation snapshot and one
  approval record.
- User-selected provider correction writes selected provider-normalized address
  without mutating entered/provider evidence.
- User-kept entered address is allowed only for decisions whose evidence
  permits it.
- Editing recipient or return-address fields clears approval metadata.
- Saved-recipient reuse reads the approval/snapshot and does not call the
  provider.
- Return-address reopen reads the approval/snapshot and does not call the
  provider.
- Checkout rejects missing, stale, blocked, provider-unavailable, or selected
  address mismatch.
- Fulfillment rejects stale validation/approval IDs and artifact/address
  mismatch.

Cost/reuse tests:

- Pressing `tab` repeatedly while validation is in flight creates one provider
  request.
- Pressing `tab` again after an exact current-input snapshot exists reuses the
  snapshot.
- Applying a checked saved recipient and pressing `tab` creates zero provider
  requests.
- Reopening Account settings after approved return address creates zero
  provider requests.
- Passive preview render, terminal resize, reconnect, autosave, checkout
  review, and fulfillment submit create zero provider requests.
- Usage report counts increase only for explicit validation calls, not for
  reuse/read/gate paths.

## Implementation Status

The backend/app contract now exists behind provider-independent types:

- provider adapter maps Lob fields into provider-independent evidence;
- app service classifies evidence into `ValidationDecision`;
- durable approval/selected-address storage exists;
- checkout and fulfillment gates consume approval records;
- repeated-tab/in-flight/snapshot reuse tests prove no duplicate provider
  calls.

The TUI minimal-keystroke flow remains intentionally out of scope here and
should consume the app review/continue/reuse contract rather than provider
payloads or storage records directly.
