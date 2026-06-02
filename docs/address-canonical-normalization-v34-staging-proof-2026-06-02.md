# Address Canonical Normalization v34 Staging Proof - 2026-06-02

Status: passed for the deployed staging provider/reuse/support-summary proof;
checkout stale handling is app-contract verified by the focused merged tests
listed below.

## Scope

Run a focused Fly staging proof for the canonical-address normalization fix:

- Lob-like provider-normalized city/state/ZIP formatting without a comma remains
  approved when the app represents the same canonical structured address with
  USPS comma formatting.
- Reusing the unchanged canonical recipient and return address does not create
  duplicate Lob validation snapshots.
- Checkout no longer treats the approved canonical address as stale.
- Redacted support summaries continue to report safe labels only.

No deliverability rules, UX decisions, autocomplete behavior, fulfillment gates,
live-send posture, provider secrets, or production config were changed.

## Target

- Fly app: `snailmail-staging`
- Observed Fly release version: `v34`
- Image observed:
  `snailmail-staging:deployment-01KT4ZB7DZ653NPQ33R4WZYH02`
- API machine: version `34`, started, `1/1` checks passing
- SSHD machine: version `34`, started, `1/1` checks passing
- Evidence timestamp: `2026-06-02T20:24:15Z`

Runtime/provider posture from the deployed proof command:

```text
storage: postgres
address_provider: lob
lob_api_key_mode: test
lob_api_base_url: unset
postgres_contract: not_run_by_this_command
```

## Structured Lob Proof

Command:

```sh
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode"'
```

Redacted result:

```text
structured_lob_validation_proof=true
storage: postgres
address_provider: lob
lob_api_key_mode: test
lob_api_base_url: unset
usage_before_lob_requests: 58
usage_before_recipient_requests: 43
usage_before_return_requests: 15
usage_after_lob_requests: 60
usage_after_recipient_requests: 44
usage_after_return_requests: 16
usage_delta_lob_requests: 2
usage_delta_recipient_requests: 1
usage_delta_return_requests: 1
postgres_contract: not_run_by_this_command
case=structured_recipient purpose=recipient input=structured provider=lob provider_mode=test provider_fixture=true status=deliverable decision=auto_continue correction=none approval_present=true validation_delta=1 reuse_created_snapshots=0 passed=true
case=structured_return_address purpose=return input=structured provider=lob provider_mode=test provider_fixture=true status=needs_correction decision=needs_user_choice correction=missing_unit approval_present=true validation_delta=1 reuse_created_snapshots=0 passed=true
passed: true
```

Acceptance covered here:

- Structured recipient validation used Lob test-mode provider evidence and
  auto-continued.
- Structured return-address validation used Lob test-mode provider evidence and
  produced the expected user-choice state.
- Reusing the checked saved recipient created `0` duplicate recipient
  validation snapshots.
- Reopening/reviewing the checked return address created `0` duplicate return
  validation snapshots.
- Usage deltas were exactly two explicit Lob validations: one recipient and one
  return address.

## Support Summary Redaction

Command shape, with known staging order IDs redacted in this record:

```sh
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && for oid in <known-staging-order-ids>; do SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders detail --order-id $oid | awk '\''/^(recipient|return)_address_summary_|^(recipient|return)_validation_|^return_address_present:|^ready_|^preflight_issue_count:|^preflight_issue:/ {print}'\''; done"'
```

Safe-label output from existing staging order A:

```text
recipient_validation_ids_match: true
recipient_validation_status: deliverable
recipient_validation_approved: true
recipient_validation_provider: lob
recipient_address_summary_state: stale_mismatch
recipient_address_summary_evidence_category: stale_mismatch
recipient_address_summary_provider: lob
recipient_address_summary_provider_mode: -
recipient_address_summary_decision: -
recipient_address_summary_correction_class: -
recipient_address_summary_approval_kind: -
recipient_address_summary_selected_source: -
recipient_address_summary_reason: stale
recipient_address_summary_validation_present: true
recipient_address_summary_approval_present: false
return_address_present: true
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
return_address_summary_state: standardized_for_mailing
return_address_summary_evidence_category: safe_standardization
return_address_summary_provider: fake
return_address_summary_provider_mode: -
return_address_summary_decision: auto_continue
return_address_summary_correction_class: safe_standardization
return_address_summary_approval_kind: user_selected_provider
return_address_summary_selected_source: provider_normalized
return_address_summary_reason: ok
return_address_summary_validation_present: true
return_address_summary_approval_present: true
ready_to_queue_lob_test_submission: false
ready_for_provider_paid_preflight: false
ready_for_fake_paid_preflight: false
ready_for_lob_test_paid_preflight: false
preflight_issue_count: 3
preflight_issue: fulfillment_submission_not_pending
preflight_issue: fulfillment_provider_submission_present
preflight_issue: letter_not_queueable
```

Safe-label output from existing staging order B:

```text
recipient_validation_ids_match: false
recipient_validation_status: -
recipient_validation_approved: false
recipient_validation_provider: -
recipient_address_summary_state: missing
recipient_address_summary_evidence_category: missing
recipient_address_summary_provider: -
recipient_address_summary_provider_mode: -
recipient_address_summary_decision: -
recipient_address_summary_correction_class: -
recipient_address_summary_approval_kind: -
recipient_address_summary_selected_source: -
recipient_address_summary_reason: missing
recipient_address_summary_validation_present: false
recipient_address_summary_approval_present: false
return_address_present: true
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
return_address_summary_state: standardized_for_mailing
return_address_summary_evidence_category: safe_standardization
return_address_summary_provider: fake
return_address_summary_provider_mode: -
return_address_summary_decision: auto_continue
return_address_summary_correction_class: safe_standardization
return_address_summary_approval_kind: user_selected_provider
return_address_summary_selected_source: provider_normalized
return_address_summary_reason: ok
return_address_summary_validation_present: true
return_address_summary_approval_present: true
ready_to_queue_lob_test_submission: false
ready_for_provider_paid_preflight: false
ready_for_fake_paid_preflight: false
ready_for_lob_test_paid_preflight: false
preflight_issue_count: 3
preflight_issue: fulfillment_submission_missing
preflight_issue: recipient_validation_missing
preflight_issue: letter_recipient_validation_missing
```

No full-address/name/body leak scan:

```text
no_address_text_detected
```

Acceptance covered here:

- Deployed `payments orders detail` support summaries continued to expose safe
  labels only, including `stale_mismatch`, `missing`, and
  `standardized_for_mailing`.
- Provider names/modes and evidence categories were safe to show.
- Full entered and normalized address lines were not printed in the recorded
  summary output.

## Checkout Canonical Stale Proof

The deployed admin command surface does not create checkout orders, and this
proof did not run an interactive SSH/TUI checkout or print checkout tokens.
The checkout acceptance point is therefore covered by focused app-contract
tests from the same v34 source rather than by a newly created staging payment:

```sh
go test ./internal/app ./internal/tui \
  -run 'TestAddressValidationContinueRejectsSelectedAddressMismatchWithoutProviderRetry|TestLaunchPathCheckoutAfterStructuredAddressAutoContinue|TestAddressValidationSupportSummaryLabels' \
  -count=1
```

Result:

```text
ok  	github.com/ryanchmelir/snail-mail/internal/app
ok  	github.com/ryanchmelir/snail-mail/internal/tui
```

Coverage:

- `TestLaunchPathCheckoutAfterStructuredAddressAutoContinue` uses a Lob-like
  provider-normalized canonical address whose city/state/ZIP line has no comma.
  The TUI applies the canonical structured mailing address with comma
  formatting and successfully creates checkout without a stale-address failure.
- `TestAddressValidationContinueRejectsSelectedAddressMismatchWithoutProviderRetry`
  proves unchanged canonical-address reuse does not create another provider
  call, while true stale mismatches remain blocked.
- `TestAddressValidationSupportSummaryLabels` verifies support summaries keep
  safe labels for exact deliverable, safe standardization, material correction,
  undeliverable, provider unavailable, stale mismatch, and missing validation
  cases.

The v34 deploy record also confirms the deployed release includes
`a1eae46 Fix checkout after Lob canonical address normalization`.

## Notes

- Lob test mode proves request/fixture integration and provider evidence
  mapping only. It does not prove real deliverability for arbitrary addresses.
- The staging image does not include `psql`, so this proof did not inspect raw
  validation rows or derive address-line formatting booleans from the database.
- The real Postgres store contract was not run by this proof command and was
  not attempted against the live staging database.
- No provider payloads, full addresses, checkout tokens, provider IDs, or
  secrets are recorded in this evidence.
