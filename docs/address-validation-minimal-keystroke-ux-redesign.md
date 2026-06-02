# Address Validation Minimal-Keystroke UX Redesign

This is a product and architecture correction note. It captures the flaws in
the current address validation flow and defines the target UX before the next
implementation slice.

## Product Principle

The Write flow should reward users who can type.

For a normal valid address, the happy path should require no validation-specific
keystrokes. `tab` means continue. If address validation is required to continue,
`tab` should run or reuse the check exactly once, then either advance or keep
the user on the same step with a concrete reason.

The user should not have to:

1. type an address;
2. press a separate key to check it;
3. press another key to accept it;
4. press another key to continue.

That exposes implementation machinery instead of product intent.

## Current Flaws

- Validation, approval, and progression are exposed as separate required
  actions. The current `v check address`, `y use address`, then `tab review`
  sequence is too many steps for the common case.
- Preview can become the first place a user discovers a Sender or Recipient
  address gate. That makes `tab` feel like it randomly jumps backward instead
  of continuing.
- Sender and Recipient failures are discovered too late. If the return address
  or recipient address is a hard checkout/fulfillment gate, the user should not
  be allowed to move far past that step with an unresolved blocker.
- The UI does not clearly distinguish safe provider standardization from
  material corrections that need visible user choice. These are different
  product decisions and must come from the app review model.
- The canonicalization model now uses the provider-normalized mailing address
  for `auto_continue` safe standardization while preserving entered text for
  audit/support. TUI should display the app-selected canonical address instead
  of inventing its own materiality rules.
- User choice is still required for provider-classified material corrections or
  risks.
- The current gate treats "approved" as a manual decision even when there is no
  meaningful decision to make.
- Cost control is not visible as a first-class UX invariant. If validation
  moves to `tab`, the app must prevent repeated Lob calls from repeated `tab`
  presses, focus churn, refreshes, reconnects, autosave, or preview rendering.
- Saved-recipient reuse exists, but the UX still needs to make reuse feel like
  "already checked" rather than another validation chore.
- Return-address validation is different from recipient validation. Lob's
  letter-create behavior treats `to` address strictness as a mailability gate,
  while `from` addresses are documented as standardized without verification.
  The app should not assume both addresses need identical UX or provider
  semantics.

## Lob Behavior That Changes The Design

Lob already performs important address handling during Print & Mail creation:

- Letter creation with an inline US `to` address creates, corrects, and
  standardizes the address whenever possible using Lob's US Address
  Verification engine. If the address does not meet the account's US Mail
  strictness setting, the request fails.
- Lob account strictness can be `Strict`, `Normal`, or `Relaxed`.
  `Strict` allows only `deliverable`; `Normal` allows deliverable plus unit
  edge cases such as missing, unnecessary, or incorrect unit; `Relaxed`
  attempts delivery regardless of address validity.
- Under `Strict` or `Normal`, non-allowed `to` addresses return `422`.
- Lob's US Verification response exposes more than normalized text:
  `deliverability`, `components`, `deliverability_analysis` with DPV signals,
  and `lob_confidence_score`. Do not infer mailability from string diffs alone.
- USPS-style DPV signals distinguish a full delivery-point match from missing
  or invalid primary/secondary information. For example, USPS Web Tools
  documents DPV confirmation and DPV footnotes such as matched components,
  missing secondary number, invalid secondary number, missing/invalid primary
  number, General Delivery, military, unique ZIP, and CMRA-related outcomes.
- Lob documents Autoverify for US Print & Mail before pieces go to print
  partners.
- Lob documents that `from` addresses are standardized uppercase without being
  modified by verification.
- Lob test API keys are useful for request shape and fixture responses, but do
  not prove arbitrary real-world deliverability.

Sources:

- [Lob managing mail settings](https://help.lob.com/print-and-mail/building-a-mail-strategy/managing-mail-settings)
- [Lob address handling](https://help.lob.com/print-and-mail/reaching-your-audience/all-about-addresses)
- [Lob US Address Verification](https://help.lob.com/address-verification/ready-to-start-av/us-av-product-suite)
- [Lob API docs](https://docs.lob.com/)
- [USPS Address Information API guide](https://www.usps.com/business/web-tools-apis/address-information-api.pdf)

Conclusion: our app still needs pre-payment evidence so users do not pay for
mail that will immediately fail, but we should not duplicate Lob by forcing
manual acceptance of every provider-normalized address.

## Target UX Contract

### Shared Rule

Leaving an address-owning step performs the cheapest safe action:

- If the current address has a reusable approved validation result, continue.
- If an exact current-input check is already in flight, show `checking...` and
  do not start another provider request.
- If an exact current-input validation snapshot already exists, reuse it.
- If the address is complete enough to check and no reusable result exists,
  run one provider check.
- If the address is incomplete, stay on the current step and say what is
  missing.
- If the provider is unavailable or the address is clearly undeliverable, stay
  on the current step with edit/retry actions.

`tab` should never silently spend twice for the same address fingerprint.

### Sender

Sender owns:

- sender name;
- return address;
- optional receipt email.

`tab` out of Sender means "continue with this sender profile." If the return
address is required and unresolved, the app checks or reuses the check before
leaving Sender.

Outcomes:

- Ready saved sender profile: continue immediately.
- Missing return address: stay on Sender.
- Complete unchecked return address: check once, then continue if acceptable.
- Cosmetic normalization only: auto-approve validation evidence and continue.
- Material correction: stay on Sender and ask for a decision.
- Undeliverable or unavailable: stay on Sender with edit/retry.

The user should not reach Preview with an unresolved Sender blocker in the
ordinary flow.

### Recipient

Recipient owns:

- recipient name;
- recipient address;
- optional saved-recipient picker.

`tab` out of Recipient means "continue with this recipient." Because recipient
validation is required before checkout/fulfillment, the app should check or
reuse validation here instead of surprising the user at Preview.

Outcomes:

- Saved recipient with current approved metadata: continue immediately.
- Saved recipient whose metadata is stale: check once or ask for correction.
- Manual complete recipient: check once.
- Cosmetic normalization only: auto-approve validation evidence and continue.
- Material correction: stay on Recipient and ask for a decision.
- Undeliverable or unavailable: stay on Recipient with edit/retry.

Preview should display the canonical/selected address already chosen by the
user. It should not be the normal place to discover basic validation work.

## Normalization And User Choice

Validation approval should mean "we have enough mailability evidence to proceed,"
not "the user accepted every provider-normalized field."

Classification:

- No change: auto-approve and continue.
- Provider-classified safe standardization: auto-approve and continue while
  selecting the provider-normalized canonical mailing address. Candidate
  examples may include casing, punctuation, USPS abbreviation, ZIP+4 addition,
  and other DPV-backed standardization, but only after the app can prove from
  provider fields that deliverability and the material delivery point did not
  change.
- Material correction: ask the user. Show entered and suggested forms. Provide
  `enter use suggested`, `o keep original`, and `e edit`.
- Undeliverable: block and ask the user to edit or retry. Do not offer
  "send anyway" for launch.
- Provider unavailable: fail closed for launch. Do not create a payment that is
  likely to turn into support/refund work.

If the user chooses `keep original`, store an explicit override tied to the
validation snapshot. The override is allowed only when the provider result and
Lob mail strictness posture indicate the original address is still acceptable
for mailing.

Do not implement this classification as naive string comparison. The first
implementation should map provider-independent validation data from Lob's
deliverability, components, deliverability analysis, and confidence fields into
an app-level `ValidationDecision`. If those fields do not prove that a change
is safe to auto-continue, ask the user or block before payment.

## Data Model Correction

The current design says approved normalized provider results become the
canonical mailed address. That is too blunt.

Replace it with:

```text
approved mailing address
  == user-selected address for this letter
  == preview address
  == rendered artifact address
  == payment audit address
  == fulfillment recipient address
```

The user-selected address may be:

- the entered address;
- a provider-normalized address;
- a provider-suggested material correction;
- an explicitly kept original address after a provider suggestion.

The validation snapshot remains durable audit evidence:

- what the user typed;
- what the provider returned;
- whether the result was mailability-approved;
- what address the user chose to mail;
- whether the choice was automatic or explicit.

Implementation likely needs either new approval fields on
`address_validations` or a first-class approval record:

- approved/mailing name;
- approved/mailing address;
- approval kind: `auto_standardized`, `user_selected_provider`,
  `user_kept_entered`, or `blocked`;
- approval reason/classification: `none`, `safe_standardization`, `material`;
- selected validation ID;
- selected at timestamp.

The exact schema can be chosen in implementation, but checkout and fulfillment
must gate against the selected mailing address, not blindly against provider
normalized fields.

## Cost Control Contract

Automatic validation is acceptable only with strict dedupe:

- Normalize and fingerprint the current address input before checking.
- Reuse approved saved-recipient and sender-profile metadata.
- Reuse exact durable validation snapshots.
- Maintain an in-session in-flight map so repeated `tab` does not create
  duplicate requests.
- Maintain an in-session checked-result cache for the current draft.
- Mark validation stale immediately when the user edits relevant fields.
- Never call a provider from render, preview refresh, terminal resize, account
  list rendering, autosave, reconnect, polling, checkout creation, or
  fulfillment submission.
- Log and count provider calls by user, purpose, provider, and outcome without
  printing addresses.
- Keep launch thresholds from the Lob cost posture docs.

## Checkout And Fulfillment Contract

Checkout should require mailability evidence and the app-selected canonical
mailing address.

Checkout may proceed only when:

- sender profile is complete and return-address policy is satisfied;
- recipient address has current validation evidence or saved reusable metadata;
- the selected mailing address equals the rendered preview input;
- provider-unavailable and undeliverable states are blocked.

Fulfillment should:

- use the exact address rendered and paid for;
- verify the selected validation/approval evidence still matches that address;
- submit to Lob with live sends disabled unless explicitly approved;
- treat Lob `422` strictness failures as final provider fail-safe evidence;
- surface a support/refund path if a paid order cannot be submitted.

For launch, keep Lob US Mail strictness at least `Normal` unless owner/product
explicitly approves `Strict` or `Relaxed`. `Relaxed` should not be the launch
default because it turns bad addresses into mailed-cost/support problems.

## TUI Screen Behavior

### Sender

Footer while return address is unresolved:

```text
tab check and continue • ctrl+s save profile • esc back
```

On `tab`:

- show `checking return address...`;
- do not advance until the check resolves;
- advance automatically only when no user decision is required.

For material suggestions:

```text
Suggested return address:
...
enter use suggested • o keep original • e edit • esc back
```

### Recipient

Footer while recipient address is unresolved:

```text
tab check and continue • right saved recipients • esc back
```

On `tab`:

- show `checking address...`;
- do not advance until the check resolves;
- advance automatically only when no user decision is required.

For material suggestions:

```text
You entered:
...
Suggested:
...
enter use suggested • o keep original • e edit • esc back
```

### Preview

Preview should be mostly read-only:

- show final selected recipient/return address;
- show address check states as confirmation, not as work;
- `tab review` appears only when all gates are satisfied;
- if a gate somehow becomes stale, show the stale reason and explicit
  `e edit sender` or `e edit recipient` rather than using `tab` to jump
  backward.

## Implementation Slices

1. Research and define the new validation decision model.
   Use Lob response fields and USPS/DPV concepts as the source of truth, not
   hand-written string-diff intuition. Add classification and
   selected-mailing-address concepts to the app layer. Decide whether to extend
   `address_validations` or add a separate approval table/record.

2. Rework recipient TUI progression.
   `tab` from Recipient checks/reuses validation and advances only when safe.
   Remove normal Preview `v check address` / `y use address` dependency for the
   common case.

3. Rework sender TUI progression.
   `tab` from Sender checks/reuses return-address validation and advances only
   when safe. Keep `ctrl+s` as explicit save profile, not a required progress
   key.

4. Update checkout gates.
   Require current validation evidence and selected mailing address match. For
   `auto_continue`, the selected mailing address is provider-normalized when
   provider output is present.

5. Update fulfillment gates.
   Verify selected mailing address, validation evidence, rendered artifact,
   payment audit, and provider submission all agree.

6. Update saved-recipient and sender-profile persistence.
   Reuse approved metadata without provider calls. Editing relevant fields
   clears stale metadata.

7. Run staging QA with Lob test credentials.
   Confirm request shape, dashboard-visible calls, dedupe behavior, and fixture
   outcomes. Do not claim arbitrary real-address deliverability from test-mode
   results.

## Acceptance Criteria

- A user with normal valid Sender and Recipient addresses can reach Letter with
  `tab` progression only; no separate validation/approval keystrokes are
  required.
- Repeated `tab` on the same address does not create repeated Lob requests.
- Saved checked recipients and ready sender profiles reuse metadata without
  provider calls.
- Provider-classified safe standardization does not stop the flow.
- Material provider changes require one clear decision.
- Undeliverable and provider-unavailable states block before payment.
- Preview never surprises the user by sending `tab` backward without an
  explicit explanation and edit action.
- Checkout and fulfillment use exactly the address the user previewed and paid
  for.
- Logs, reports, and errors do not expose full addresses or letter content.

## Open Product Decisions

- Whether launch should use Lob US Mail strictness `Normal` or `Strict`.
  `Normal` probably fits a consumer novelty product better because it avoids
  overblocking secondary-unit edge cases, but this needs owner approval.
- Which provider fields are sufficient to classify safe standardization versus
  material correction. Do not let this be owned by UX copy or string diffs
  alone. Address should map Lob's `deliverability`, `components`,
  `deliverability_analysis`, DPV footnotes, and confidence data into a
  provider-independent decision.
- Whether `keep original` should be allowed for every deliverable-ish result or
  only for safe-standardization/material-corrected states accepted under Lob
  `Normal`.
- Whether return-address checks can be lighter than recipient checks because
  Lob letter creation does not verify `from` the same way it verifies `to`.
- Whether a post-payment Lob strictness `422` should automatically trigger a
  refund workflow or first enter a support review queue.
