# Fulfillment Support Cancel Staging Acceptance - 2026-06-02

Status: passed for staging support-safety evidence. No cancellation was applied.

This record verifies the staged operator command
`snailmail-admin fulfillment submissions cancel-before-submission` without
running a worker, broad queue scan, provider retry, real mail submission, or
live-send guard change.

## Target

```text
fly_app: snailmail-staging
fly_release: v29
fly_release_id: YgoYklRLL8Xo3f0Bn8LkjOPJ
fly_image: registry.fly.io/snailmail-staging:deployment-01KT4CSEWJ4NEKSGF79A31J860
api_machine_version: 29
sshd_machine_version: 29
healthz: ok
```

Runtime guardrails checked inside the staging API process:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_PROVIDER=fake
LOB_API_KEY_MODE=test
```

## Command Discovery

Command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && ./snailmail-admin fulfillment submissions help"'
```

Observed usage includes:

```text
snailmail-admin fulfillment submissions cancel-before-submission [--order-id ID|--submission-id ID] [--dry-run|--apply --confirm-pre-provider-cancel]
```

## Dry-Run Default

The proof used the existing Lob test-mode submitted row from prior fulfillment
preflight evidence:

```text
fulfillment_submission_id: fulfill_7a64511a683c4685997fd5081b386003
```

Command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment submissions cancel-before-submission \
      --submission-id fulfill_7a64511a683c4685997fd5081b386003"'
```

Observed result summary:

```text
fulfillment_cancel_before_submission=true
mode: dry-run
lookup: submission_id
applied: false
already_cancelled: false
letter_state: submitted_to_provider
mail_order_status: paid
payment_attempt_status: paid
payment_provider: stripe
payment_provider_references_present: true
payment_intent_status: succeeded
fulfillment_submission_status: submitted
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: true
fulfillment_attempt_count: 0
fulfillment_lease_present: false
fulfillment_failure_code: -
fulfillment_failure_message_present: false
ready_for_pre_submission_cancel: false
cancel_issue_count: 2
cancel_issue: fulfillment_provider_submission_present
cancel_issue: fulfillment_submission_already_submitted
operator_note: not safe to cancel through this command; inspect issues before any support action
```

This proves no flags means dry-run and that the submitted/provider-backed row
is not considered ready for pre-submission cancellation.

## Unsafe Apply Refusal

Command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment submissions cancel-before-submission \
      --submission-id fulfill_7a64511a683c4685997fd5081b386003 \
      --apply \
      --confirm-pre-provider-cancel"'
```

Observed result:

```text
exit_status: 1
error: fulfillment pre-submission cancel blocked
mode: apply
applied: false
ready_for_pre_submission_cancel: false
cancel_issue: fulfillment_provider_submission_present
cancel_issue: fulfillment_submission_already_submitted
```

No cancellation was applied because the row already has provider-submission
evidence and is already `submitted`.

## Post-Check

Targeted read-only detail after the refused apply confirmed the row remained
submitted:

```text
submission_id: fulfill_7a64511a683c4685997fd5081b386003
letter_state: submitted_to_provider
provider: lob
provider_submission_id: ltr_...REDACTED
status: submitted
attempt_count: 0
next_attempt_at: -
lease_owner: -
failure_code: -
```

## Support-Safe Output Check

The dry-run output was checked for obvious support-safety leaks:

```text
support_safe_output=true
```

The output did not include raw Lob provider ids, raw Stripe provider references,
checkout URLs, full addresses, letter body text, or preview text. Provider
submission state was represented as
`fulfillment_provider_submission_id_present: true`.

## Result

Staging acceptance passed for the support-safe pre-submission cancel command:

- command is present in the deployed admin binary;
- dry-run is the default;
- submitted/provider-backed rows are refused;
- explicit apply against an unsafe row exits nonzero and does not mutate it;
- output remains support-safe;
- fulfillment enabled, worker loop, and live sends remain disabled.

No owner-approved pending unsubmitted target was provided, so no successful
pre-submission cancellation was applied.
