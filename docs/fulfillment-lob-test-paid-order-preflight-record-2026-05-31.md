# Fulfillment Lob Test-Mode Paid-Order Preflight Record - 2026-05-31

Status: blocked before Lob test letter creation.

This record captures the staging-safe preflight for one explicit paid order:

```text
mail_order_id: order_de63af5c7f76bd89b0ff7821bccf143e
fulfillment_submission_id: fulfill_7a64511a683c4685997fd5081b386003
fly_app: snailmail-staging
fly_process_group: api
latest_observed_fly_release: v18
latest_observed_image: registry.fly.io/snailmail-staging:deployment-01KSZ29CCX2GMQ41VDWN3AQCET
```

No worker loop was started. No broad queue claim was run. Live sends remained
disabled. The only mutating command created one explicit pending Lob
submission for the supplied order.

## Guardrails

Staging health returned `ok`.

The runtime guardrail check reported:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_PAYMENT_PROVIDER=stripe
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
LOB_API_KEY_MODE=test
```

The app default fulfillment provider remains `fake`; the explicit preflight
commands overrode `SNAILMAIL_FULFILLMENT_PROVIDER=lob` only inside the
operator command invocation. `LOB_API_KEY` was checked by mode only and was not
printed.

## Read-Only Pre-Queue Detail

Command shape:

```bash
./snailmail-admin payments orders detail \
  --order-id order_de63af5c7f76bd89b0ff7821bccf143e
```

Result:

```text
error: load fulfillment submission for order order_de63af5c7f76bd89b0ff7821bccf143e: not found
```

This command still requires a fulfillment submission for `--order-id`, so it
could not produce a pre-queue readiness report before the queue boundary
created the submission.

## Queue Dry-Run

Command shape:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
./snailmail-admin fulfillment queue paid-order \
  --order-id order_de63af5c7f76bd89b0ff7821bccf143e \
  --dry-run
```

Result:

```text
fulfillment_queue_paid_order=true
mode: dry-run
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
mail_order_status: paid
payment_attempt_status: paid
payment_provider: stripe
payment_provider_references_present: true
payment_intent_status: succeeded
rendered_artifact_id: artifact_38f3891d5188255e7908580df972e85e
rendered_artifact_hash: sha256:60741c4157a40acef53b65611eff66b9141898efba3f89a2e3d79a78ba182020
rendered_artifact_page_count: 1
rendered_artifact_byte_count: 830
recipient_validation_id_present: true
return_validation_required: true
created: false
fulfillment_submission_id: -
ready_to_queue_lob_test_submission: true
ready_for_lob_test_paid_preflight: false
queue_issue_count: 0
```

## Queue Apply

Command shape:

```bash
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
./snailmail-admin fulfillment queue paid-order \
  --order-id order_de63af5c7f76bd89b0ff7821bccf143e \
  --confirm-lob-test-mode \
  --confirm-queue-one
```

Result:

```text
mode: apply
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
created: true
fulfillment_submission_id: fulfill_7a64511a683c4685997fd5081b386003
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
ready_to_queue_lob_test_submission: true
ready_for_lob_test_paid_preflight: true
queue_issue_count: 0
```

Exactly one pending Lob submission was created for the explicit order.

## Post-Queue Detail

Command shape:

```bash
./snailmail-admin payments orders detail \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003
```

Result:

```text
payment_order_detail=true
lookup: submission_id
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
validation is approved with provider `fake`. This order does not prove full Lob
Address Verification evidence for the return address.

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
error: submit Lob test submission fulfill_7a64511a683c4685997fd5081b386003: invalid argument
```

The submission remained pending:

```text
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
fulfillment_next_attempt_at: -
fulfillment_lease_owner: -
preflight_issue_count: 0
```

No raw Lob provider id was returned or recorded.

## Provider Inspection

After the submit error, provider inspection by fulfillment metadata reported:

```text
provider_inspection_supported: true
provider_inspection_provider: lob
provider_inspection_lookup_mode: metadata
provider_inspection_found: false
provider_inspection_match_count: 0
provider_inspection_submission_id: <redacted>
provider_inspection_raw_status: -
provider_inspection_status: -
provider_inspection_checked_at: 2026-05-31T14:30:30Z
provider_inspection_message: no Lob letters found by fulfillment metadata
```

This means there is no dashboard-visible Lob test-mode letter for this order
from this run. The likely cause is a local pre-submit validation/parsing failure
before Lob accepted a letter, but this is an inference from the local status and
metadata inspection, not a confirmed root cause.

## Result

The paid-order queue boundary is verified in staging for this order. The Lob
test-mode provider submit proof is not complete because the explicit
`submit-lob-test` command returned `invalid argument` and provider inspection
found no Lob letter by metadata.

Do not retry automatically. Do not start the worker loop. Do not enable live
sends. The next step is to fix the submit-path validation/parsing failure or
choose a staging order whose canonical recipient and return addresses are
compatible with the current Lob adapter's temporary address parser, then rerun
the same explicit path.
