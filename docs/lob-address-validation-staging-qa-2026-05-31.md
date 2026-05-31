# Lob Address Validation Staging QA

Date: 2026-05-31
Status: passed for staging Lob test-mode provider integration.

This records the Address QA run after Platform switched staging to Lob
test-mode address validation. The source of truth for the posture remains
`docs/lob-address-validation-staging-test-posture-2026-05-31.md`.

No production config was changed by Address. No autocomplete path was enabled.
No checkout or fulfillment gate was relaxed. Fulfillment stayed disabled,
worker loop stayed disabled, and live sends stayed disabled.

## Target

```text
Fly app: snailmail-staging
Current Fly machine version: v18
Current image: registry.fly.io/snailmail-staging:deployment-01KSZ29CCX2GMQ41VDWN3AQCET
Latest committed deploy record: docs/staging-main-5a9f1ca-lob-stripe-deploy-2026-05-31.md
Committed deploy record release: v17
```

Health check:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

## Runtime Guardrails

Runtime env was checked from the staging API process without printing secrets:

```text
SNAILMAIL_ENV=staging
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_STORAGE=postgres
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
LOB_API_KEY_MODE=test
LOB_API_BASE_URL=unset
```

Result:

```text
runtime_provider_lob: pass
lob_api_key_mode_test: pass
lob_api_base_url_unset: pass
fulfillment_guards_disabled: pass
```

## Method

The staging image does not include a Go toolchain or a general address-QA admin
command, so Address used a temporary Linux QA helper binary uploaded to
`/tmp/snailmail-staging-address-qa` on the staging API machine. The helper ran
inside the staging runtime environment and called the same app services used by
the TUI-facing address flows:

- `AddressValidationService`
- `ContactService`
- `ReturnAddressService`
- `AddressValidationUsageService`
- passive preview/review/gate read paths

The helper printed only status names and aggregate counts. It did not print
full names, address lines, secrets, checkout URLs, provider response bodies, or
raw provider object IDs. The helper binary was removed from staging after the
run.

## Baseline Usage Report

Read-only usage report before QA:

```text
address_validation_usage=true
generated_at: 2026-05-31T13:38:29Z
window_since: 2026-05-31T00:00:00Z
window_until: 2026-06-01T00:00:00Z
provider_filter: lob
purpose_filter: -
total_requests: 2
approved_requests: 0
lob_requests: 2
lob_unit_cost_cents: 5.0000
lob_estimated_cost_usd: 0.1000
operator_note: counts come from persisted validation snapshots; no address text is included
```

Baseline buckets:

```text
lob recipient provider_unavailable provider_error: 1 request, 0 approved
lob recipient undeliverable undeliverable: 1 request, 0 approved
```

The baseline already contained two Lob snapshots from earlier staging activity.
The QA below is evaluated by deltas from that baseline.

## QA Result

Temporary helper output:

```text
staging_lob_address_validation_qa=true
qa_started_at=2026-05-31T13:38:49Z
qa_run_id=qa-20260531T133849Z
runtime_provider_lob=pass
lob_api_key_mode_test=pass
lob_api_base_url_unset=pass
fulfillment_guards_disabled=pass
store=postgres
baseline_lob_total_requests=2
baseline_lob_approved_requests=0
baseline_lob_requests=2
baseline_lob_recipient_requests=2
baseline_lob_return_requests=0
qa_user_created=true
saved_recipient_initial_needs_check=pass
recipient_validation_snapshot_created=pass status=deliverable correction=none approved=false
recipient_lob_snapshot_delta=pass delta=1
saved_recipient_reuse_no_lob_delta=pass
saved_recipient_edit_clears_metadata=pass
return_address_initial_needs_check=pass
return_lob_snapshot_delta=pass delta=1
return_address_reopen_no_lob_delta=pass
passive_navigation_preview_checkout_no_lob_delta=pass
final_lob_total_requests=4
final_lob_approved_requests=2
final_lob_requests=4
final_lob_recipient_requests=3
final_lob_return_requests=1
qa_total_lob_delta=2
qa_recipient_lob_delta=1
qa_return_lob_delta=1
qa_result=pass
```

Interpretation:

- An explicit recipient address check created exactly one new Lob recipient
  snapshot.
- Approving that snapshot and saving it onto the saved recipient made the saved
  recipient reusable.
- Reusing the approved saved recipient did not create another Lob request.
- Editing the saved recipient cleared validation metadata and did not create a
  Lob request.
- An explicit return-address check created exactly one new Lob return-address
  snapshot.
- Reopening/reviewing Account return-address state did not create another Lob
  request.
- Passive review/read paths for saved recipients, return address, preview, and
  checkout gate/read-model checks did not create another Lob request.

## Post-QA Usage Report

Read-only usage report after QA:

```text
address_validation_usage=true
generated_at: 2026-05-31T13:39:04Z
window_since: 2026-05-31T00:00:00Z
window_until: 2026-06-01T00:00:00Z
provider_filter: lob
purpose_filter: -
total_requests: 4
approved_requests: 2
lob_requests: 4
lob_unit_cost_cents: 5.0000
lob_estimated_cost_usd: 0.2000
operator_note: counts come from persisted validation snapshots; no address text is included
```

Post-QA buckets:

```text
lob recipient deliverable deliverable: 1 request, 1 approved
lob recipient provider_unavailable provider_error: 1 request, 0 approved
lob recipient undeliverable undeliverable: 1 request, 0 approved
lob return deliverable deliverable: 1 request, 1 approved
```

Delta from baseline:

```text
total Lob requests: +2
recipient Lob requests: +1
return-address Lob requests: +1
approved Lob snapshots: +2
unexpected passive/reuse requests: +0
```

## Requested QA Matrix

```text
runtime provider is lob with LOB_API_KEY_MODE=test: pass
baseline usage report: pass
explicit recipient address check creates a Lob snapshot: pass
approved saved recipient reuses validation without another Lob call: pass
editing saved recipient clears checked metadata: pass
explicit return-address check creates a Lob snapshot: pass
reopening Account settings does not create another return-address check: pass
passive navigation/reconnect/preview/checkout does not call Lob: pass
```

## Postgres Contract Status

The local Postgres contract command was checked again:

```text
command: go test -v ./internal/storage/postgres -run TestStoreContractPostgres -count=1
result: skipped
reason: SNAILMAIL_TEST_DATABASE_URL is not set
```

This remains the existing follow-up. A skipped contract is not passing evidence
for a future Lob launch switch.

## What Lob Test Mode Proves

This staging QA proves:

- staging can instantiate the Lob address-validation provider;
- staging can authenticate to Lob with a test key without exposing the secret;
- explicit user-triggered recipient and return-address validation paths create
  durable provider=`lob` snapshots;
- approved saved-recipient validation metadata can be reused without another
  provider call;
- editing a saved recipient clears checked metadata;
- approved return-address validation can be reused without another provider
  call;
- passive TUI-facing review/gate paths do not create provider calls;
- usage reporting reflects the Lob snapshots without calling Lob or printing
  address text.

This staging QA does not prove:

- real deliverability for arbitrary addresses;
- live USPS/CASS correction or standardization for arbitrary input;
- that a person at a deliverable address can or will receive a mailpiece;
- production Lob credentials, billing, or live fulfillment behavior;
- address autocomplete behavior.

## Remaining Posture

- Staging may remain on Lob test-mode address validation for provider-visible
  staging integration work, subject to the runbook thresholds.
- Production remains out of scope.
- Autocomplete remains out of scope.
- Fulfillment live sends remain disabled.
- Rollback remains config-only to
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake`.
