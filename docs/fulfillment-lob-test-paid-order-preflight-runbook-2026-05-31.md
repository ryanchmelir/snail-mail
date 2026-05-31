# Fulfillment Lob Test-Mode Paid-Order Preflight Runbook

Date: 2026-05-31
Status: implementation/runbook; staging execution requires an operator-approved
paid `mail_order_id` on the deployed exact release.

This runbook replaces the fake-provider-only staging proof as the next
fulfillment preflight. The goal is to create exactly one pending fulfillment
submission from exactly one paid, validated staging order, then submit only that
explicit submission through Lob test mode so the integration is visible in
Lob's dashboard/logs while remaining unable to generate real mail.

This does not approve live sends, does not submit live Lob mail, does not start
the worker loop, and does not claim a broad queue.

## Required Safety Posture

Every command below must run with:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_PROVIDER=lob
LOB_API_KEY=test_...
```

The admin commands fail closed if fulfillment is enabled, worker loop is
enabled, live sends are enabled, the provider is not `lob`, or the Lob key does
not begin with `test_`.

## Operator Variables

```bash
set -euo pipefail
set +x

export EXPECTED_COMMIT="<approved-release-short-sha>"
export FLY_APP="snailmail-staging"
export FLY_PROCESS_GROUP="api"
export MAIL_ORDER_ID="<operator-approved-paid-order-id>"
export PREFLIGHT_TS="$(date -u +%Y%m%dT%H%M%SZ)"
export PREFLIGHT_LOG_DIR="${TMPDIR:-/tmp}/snailmail-lob-test-fulfillment-$PREFLIGHT_TS"
mkdir -p "$PREFLIGHT_LOG_DIR"
```

The integration owner must fill `EXPECTED_COMMIT` from the exact release under
approval. The operator must fill `MAIL_ORDER_ID` from paid staging evidence; do
not use a latest-order shortcut.

## 1. Confirm Release And Guardrails

```bash
test "$EXPECTED_COMMIT" != "<approved-release-short-sha>"
test "$MAIL_ORDER_ID" != "<operator-approved-paid-order-id>"
git rev-parse --short HEAD | tee "$PREFLIGHT_LOG_DIR/local-commit.txt"
test "$(git rev-parse --short HEAD)" = "$EXPECTED_COMMIT"
git status --short | tee "$PREFLIGHT_LOG_DIR/git-status.txt"
test ! -s "$PREFLIGHT_LOG_DIR/git-status.txt"

flyctl releases -a "$FLY_APP" --image | tee "$PREFLIGHT_LOG_DIR/fly-release.txt"
curl -fsS "https://$FLY_APP.fly.dev/healthz" | tee "$PREFLIGHT_LOG_DIR/healthz.txt"
```

Check env without printing secrets:

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command 'sh -lc "for k in SNAILMAIL_FULFILLMENT_ENABLED SNAILMAIL_FULFILLMENT_WORKER_LOOP SNAILMAIL_FULFILLMENT_LIVE_SENDS SNAILMAIL_FULFILLMENT_PROVIDER SNAILMAIL_PAYMENT_PROVIDER SNAILMAIL_ADDRESS_VALIDATION_PROVIDER; do if printenv \"$k\" >/dev/null 2>&1; then printf \"%s=%s\n\" \"$k\" \"$(printenv \"$k\")\"; else echo \"$k=missing\"; fi; done; case \"${LOB_API_KEY:-}\" in test_*) echo LOB_API_KEY_MODE=test;; live_*) echo LOB_API_KEY_MODE=live;; \"\") echo LOB_API_KEY_MODE=missing;; *) echo LOB_API_KEY_MODE=unknown;; esac"'
```

Required result:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_PROVIDER=lob
LOB_API_KEY_MODE=test
```

Stop on any other value.

## 2. Read-Only Paid Order Detail Before Queue

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders detail --order-id \"$MAIL_ORDER_ID\"'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/payment-order-detail-before-queue.txt"
```

Required result before queueing:

```text
payment_order_detail=true
lookup: order_id
mail_order_status: paid
payment_attempt_status: paid
payment_provider: stripe
payment_intent_status: succeeded
payment_intent_artifact_match: true
artifact_matches_order: true
fulfillment_submission_id: -
recipient_validation_approved: true
return_validation_approved: true
ready_to_queue_lob_test_submission: true
ready_for_lob_test_paid_preflight: false
preflight_issue_count: 1
preflight_issue: fulfillment_submission_missing
```

Stop if any other issue appears. If a fulfillment submission already exists,
switch to the submission detail command in step 5 and do not create another
submission.

## 3. Queue Dry-Run For One Paid Order

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin fulfillment queue paid-order --order-id \"$MAIL_ORDER_ID\" --dry-run'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/queue-paid-order-dry-run.txt"
```

Required result:

```text
fulfillment_queue_paid_order=true
mode: dry-run
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
ready_to_queue_lob_test_submission: true
ready_for_lob_test_paid_preflight: false
queue_issue_count: 0
```

Stop if any `queue_issue` appears.

## 4. Create One Pending Lob Test Submission

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin fulfillment queue paid-order --order-id \"$MAIL_ORDER_ID\" --confirm-lob-test-mode --confirm-queue-one'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/queue-paid-order-apply.txt"
```

Required result:

```text
mode: apply
provider: lob
created: true
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
ready_for_lob_test_paid_preflight: true
queue_issue_count: 0
```

Capture the printed `fulfillment_submission_id`:

```bash
export FULFILLMENT_SUBMISSION_ID="$(awk -F': ' '/^fulfillment_submission_id:/ {print $2}' "$PREFLIGHT_LOG_DIR/queue-paid-order-apply.txt" | tail -1)"
test -n "$FULFILLMENT_SUBMISSION_ID"
test "$FULFILLMENT_SUBMISSION_ID" != "-"
```

## 5. Verify Paid Order, Artifact, And Submission Detail

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders detail --submission-id \"$FULFILLMENT_SUBMISSION_ID\"'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/payment-order-detail.txt"
```

Required result:

```text
payment_order_detail=true
mail_order_status: paid
payment_attempt_status: paid
payment_provider: stripe
payment_intent_status: succeeded
payment_intent_artifact_match: true
artifact_matches_order: true
artifact_matches_submission: true
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
recipient_validation_approved: true
return_validation_approved: true
ready_for_lob_test_paid_preflight: true
preflight_issue_count: 0
```

Stop if any `preflight_issue` appears.

## 6. Submit Only The Explicit Lob Test Submission

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin fulfillment submissions submit-lob-test --submission-id \"$FULFILLMENT_SUBMISSION_ID\" --confirm-lob-test-mode'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/lob-test-submit.txt"
```

Required result:

```text
lob_test_submission_submit=true
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
before_status: pending
provider_submission_id_present: true
provider_submission_id_redacted: ltr_...
fulfillment_attempt_count: 0
rendered_artifact_id: artifact_...
rendered_artifact_hash: sha256:...
rendered_artifact_page_count: 1
lob_request_attempted: true
operator_note: Lob test-mode submit path completed; live sends remained disabled
```

`after_status` may be `submitted` or `accepted` depending on Lob's test-mode
response status. Stop if the command returns an error, live sends are reported
as enabled, the provider submission id is absent, or the output prints a raw
provider id.

If the command fails, it must still print redacted failure evidence before
returning nonzero:

```text
lob_test_submission_submit=false
before_status: pending
after_status: pending
provider_submission_id_present: false
fulfillment_attempt_count: 0
lob_request_attempted: false|true|unknown
failure_phase: pre_lob_request|lob_response|lob_request_error|unknown
failure_code:
failure_message:
```

`failure_phase=pre_lob_request` means no Lob letter should exist for this
submission. Address parsing errors include whether the recipient or return
address could not be converted into Lob's temporary structured request shape;
do not retry until the underlying readiness data is corrected.

## 7. Evidence Record

Record these fields only:

```text
target_release_commit:
fly_release:
mail_order_id:
fulfillment_submission_id:
fulfillment_submission_provider: lob
before_status: pending
after_status:
provider_submission_id_redacted:
rendered_artifact_id:
rendered_artifact_hash:
rendered_artifact_page_count:
lob_dashboard_checked_by:
lob_dashboard_checked_at:
```

Do not paste full addresses, names, letter body, preview lines, checkout URLs,
raw Stripe provider ids, raw Lob provider ids, API keys, webhook tokens, or
database URLs into the evidence record.

## Stop And Rollback

Stop immediately if any command reports a guardrail mismatch, more than one
candidate is implied, queue/detail issues are present, Lob returns an error, or
the submission moves to `submission_unknown`, `retry_exhausted`, or `failed`.

Rollback posture:

- Do not retry automatically.
- Do not enable the worker loop.
- Do not enable live sends.
- Inspect the single submission by id.
- Use Lob test-mode dashboard/logs for provider reconciliation.
- Escalate before manually changing any fulfillment state.

## Remaining Live-Send Blockers

Passing this runbook proves the paid-order queue boundary and Lob test-mode
provider submit path for one staging order only. Live Lob sends remain blocked
on exact-release live-send preflight, production Lob account/webhook/secret
review, central log retention posture, and explicit principal/product approval.
