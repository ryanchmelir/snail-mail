# Fulfillment Lob Test-Mode Paid-Order Submit Rerun - 2026-06-01

Status: passed with dashboard-visible Lob test-mode letter evidence.

This record captures the staging-safe rerun for the existing paid order and
fulfillment submission after the `submit-lob-test` diagnostic fix was deployed
to Fly staging release `v19`.

```text
mail_order_id: order_de63af5c7f76bd89b0ff7821bccf143e
fulfillment_submission_id: fulfill_7a64511a683c4685997fd5081b386003
fly_app: snailmail-staging
fly_process_group: api
fly_release: v19
fly_image: registry.fly.io/snailmail-staging:deployment-01KT1M29JH3HTQZES6ZP0Q8EXH
```

No worker loop was started. No broad queue scan or claim was run. No automatic
retry was run. No replacement order or replacement submission was created. Live
sends remained disabled.

## Guardrails

Staging health returned `ok`.

Runtime guardrails reported:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
LOB_API_KEY_MODE=test
```

The staging default fulfillment provider remains `fake`. The submit and
provider-inspection commands set `SNAILMAIL_FULFILLMENT_PROVIDER=lob` only for
that single command invocation because the target submission's provider is
`lob`. The commands also forced fulfillment enabled, worker loop, and live
sends to `false`.

## Pre-Submit Detail

Command shape:

```bash
./snailmail-admin payments orders detail \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003
```

Result:

```text
payment_order_detail=true
lookup: submission_id
mail_order_id: order_de63af5c7f76bd89b0ff7821bccf143e
letter_state: queued
mail_order_status: paid
payment_attempt_status: paid
payment_provider: stripe
payment_intent_status: succeeded
payment_intent_artifact_match: true
rendered_artifact_id: artifact_38f3891d5188255e7908580df972e85e
rendered_artifact_hash: sha256:60741c4157a40acef53b65611eff66b9141898efba3f89a2e3d79a78ba182020
rendered_artifact_page_count: 1
rendered_artifact_byte_count: 830
artifact_matches_order: true
artifact_matches_submission: true
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
fulfillment_next_attempt_at: -
fulfillment_lease_owner: -
recipient_validation_ids_match: true
recipient_validation_status: deliverable
recipient_validation_approved: true
recipient_validation_provider: lob
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
ready_for_provider_paid_preflight: true
ready_for_lob_test_paid_preflight: true
preflight_issue_count: 0
```

Known caveat: recipient validation is approved with provider `lob`; return
validation is approved with provider `fake`. This order still does not prove
full Lob Address Verification evidence for the return address.

## Explicit Lob Test Submit

Command shape:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
./snailmail-admin fulfillment submissions submit-lob-test \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003 \
  --confirm-lob-test-mode
```

Result:

```text
lob_test_submission_submit=true
submission_id: fulfill_7a64511a683c4685997fd5081b386003
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
before_status: pending
after_status: submitted
provider_submission_id_present: true
provider_submission_id_redacted: ltr_...1924
fulfillment_attempt_count: 0
fulfillment_next_attempt_at: -
rendered_artifact_id: artifact_38f3891d5188255e7908580df972e85e
rendered_artifact_hash: sha256:60741c4157a40acef53b65611eff66b9141898efba3f89a2e3d79a78ba182020
rendered_artifact_page_count: 1
rendered_artifact_byte_count: 830
lob_request_attempted: true
operator_note: Lob test-mode submit path completed; live sends remained disabled
```

The raw Lob provider id was not recorded.

## Provider Inspection

Command shape:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
./snailmail-admin fulfillment submissions inspect-provider \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003
```

The operator output was redacted before sharing or saving outside the operator
environment:

```text
provider_submission_id: ltr_...REDACTED
status: submitted
attempt_count: 0
next_attempt_at: -
lease_owner: -
failure_code: -
failure_message: -

provider_inspection_supported: true
provider_inspection_provider: lob
provider_inspection_lookup_mode: provider_submission_id
provider_inspection_found: true
provider_inspection_match_count: 1
provider_inspection_submission_id: ltr_...REDACTED
provider_inspection_raw_status: rendered
provider_inspection_status: accepted
provider_inspection_checked_at: 2026-06-01T13:35:55Z
provider_inspection_message: found Lob letter by provider submission id
```

This is the dashboard-visible Lob test-mode evidence for the target order.

## Post-Submit Detail

Command shape:

```bash
./snailmail-admin payments orders detail \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003
```

Result:

```text
letter_state: submitted_to_provider
mail_order_status: paid
payment_attempt_status: paid
payment_intent_status: succeeded
payment_intent_artifact_match: true
artifact_matches_order: true
artifact_matches_submission: true
fulfillment_submission_status: submitted
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: true
fulfillment_attempt_count: 0
fulfillment_next_attempt_at: -
fulfillment_lease_owner: -
recipient_validation_approved: true
recipient_validation_provider: lob
return_validation_approved: true
return_validation_provider: fake
preflight_issue_count: 3
preflight_issue: fulfillment_submission_not_pending
preflight_issue: fulfillment_provider_submission_present
preflight_issue: letter_not_queueable
```

The post-submit issues are expected after a successful submit because the row
is no longer pending and now has a provider submission id.

## Result

The explicit Lob test-mode submit path is now proven for the existing staging
order and submission. A Lob test-mode letter exists and was found by read-only
provider inspection. Live sends remain blocked.
