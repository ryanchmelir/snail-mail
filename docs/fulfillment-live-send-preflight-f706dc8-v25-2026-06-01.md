# Fulfillment Live-Send Safety Preflight - f706dc8 / Fly v25 - 2026-06-01

Status: passed for staging safety/admin evidence. Live sends remain disabled and
are not approved.

This record reruns the fulfillment live-send safety/preflight evidence pass
against the exact integrated release now deployed to Fly staging. It does not
authorize real physical mail, start a worker, broaden queue targeting, or relax
Lob live-send guards.

## Target

```text
source_commit: f706dc8bede7b75ff65fd404f038326411133e6d
fly_app: snailmail-staging
fly_release: v25
fly_release_id: 9zA0gKNwwbBAqT3B3ZB7Rlb6
fly_image: registry.fly.io/snailmail-staging:deployment-01KT27GGPHJWE0T2JCQ21HNTHN
api_machine_version: 25
sshd_machine_version: 25
```

Health and release status:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
api: started, iad, 1/1 checks passing
sshd: started, iad, 1/1 checks passing
```

## Guardrails

Runtime guardrails were checked inside the staging API process without printing
secret values:

```text
SNAILMAIL_ENV=staging
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=set
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=set
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
```

No live worker was started. No worker loop was started. No live Lob mail was
submitted. No fulfillment queue scan or broad claim command was run.

## Exact Release Code Evidence

The deployed release commit includes the fulfillment safety hardening merge:

```text
safety_merge_in_f706dc8: yes
safety_merge_commit: 124b9b6daf18fa5c3c2e038448bab8b77373c691
```

The safety hardening document exists at the deployed commit:

```text
docs/fulfillment-live-send-safety-hardening-2026-06-01.md
```

Exact-commit checks were run from a detached worktree at `f706dc8`:

```text
git rev-parse --short HEAD: f706dc8
git status --short: clean
git diff --check: passed
go test ./...: passed
go vet ./...: passed
```

Focused safety tests also passed at `f706dc8`:

```text
TestFulfillmentServiceQueuePaidOrderDoesNotCreateSecondActiveLobSubmission: passed
TestFulfillmentWorkerLeasePreventsDuplicateProviderSubmission: passed
TestFulfillmentWorkerDoesNotAutoRetrySubmissionUnknown: passed
cmd/snailmail-admin fulfillment recovery tests: passed
```

This verifies the target release contains the duplicate-worker lease proof, Lob
queue idempotency proof, and `submission_unknown` no-auto-retry proof.

## Lob Test-Mode Verification

The standalone Lob test-mode verification command was rerun in staging with
fulfillment disabled, worker loop disabled, and live sends disabled. This
creates only a Lob test-mode verification letter and does not use storage or
queued user letters.

Command shape:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    SNAILMAIL_RETURN_NAME=\"Snail Mail\" \
    SNAILMAIL_RETURN_ADDRESS=\"<synthetic test return address>\" \
    ./snailmail-admin fulfillment lob verify-test-submit \
      --confirm-lob-test-mode \
      --idempotency-key \"live-preflight-v25-<timestamp>\" \
      --timeout-seconds 20"'
```

Observed redacted result:

```text
lob_test_submission_verified=true
provider: lob
key_mode: test
live_sends_allowed: false
response_shape_valid: true
provider_submission_id: ltr_...REDACTED
raw_status: processed
status: submitted
idempotency_key: live-preflight-v25-20260601T190836Z
artifact_hash: sha256:6c7f4f8f1c6c28ab1024b08b58f8e03132e0f6daadc865ef85bc0c4c45e4e348
page_count: 1
verified_at: 2026-06-01T19:08:36Z
operator_note: Lob test-mode submission returned a known status; no live mail was authorized by this command
```

## Routed Alert Smoke

The routed alert smoke was rerun before any worker or live-send command.

Command shape:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment alerts webhook-smoke \
      --confirm-alert-smoke"'
```

Observed output:

```text
fulfillment_alert_webhook_smoke=true
sink: webhook
url_host: snailmail-staging.fly.dev
token_configured: true
timeout_seconds: 5
```

Receiver log evidence:

```text
2026-06-01T19:06:04Z fulfillment alert webhook received owner=platform-staging-smoke source=admin_smoke code=fulfillment_alert_webhook_smoke severity=info count=1 consecutive_runs=1
```

## Admin List Checks

The attention-state list check was rerun with fulfillment disabled, worker loop
disabled, and live sends disabled:

```bash
./snailmail-admin fulfillment submissions list \
  --status pending,submission_unknown,retry_exhausted,failed \
  --limit 50
```

Observed result:

```text
no fulfillment submissions matched
```

The submitted/accepted list was used only to identify the existing Lob
test-mode row for read-only detail and provider inspection:

```text
fulfill_7a64511a683c4685997fd5081b386003  submitted  lob  ltr_...REDACTED  attempts=0  next_attempt=-  lease=-
```

No fresh paid order was required for this pass because the scope was read-only
admin and safety evidence, not a new queue or submit path.

## Paid Order Detail Check

Read-only paid-order detail was rerun for the known Lob test-mode submission:

```bash
./snailmail-admin payments orders detail \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003
```

Observed result summary:

```text
mail_order_id: order_de63af5c7f76bd89b0ff7821bccf143e
letter_state: submitted_to_provider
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
fulfillment_submission_id: fulfill_7a64511a683c4685997fd5081b386003
fulfillment_submission_status: submitted
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: true
fulfillment_attempt_count: 0
fulfillment_next_attempt_at: -
fulfillment_lease_owner: -
recipient_validation_ids_match: true
recipient_validation_status: deliverable
recipient_validation_approved: true
recipient_validation_provider: lob
return_address_present: true
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
ready_to_queue_lob_test_submission: false
ready_for_lob_test_paid_preflight: false
preflight_issue_count: 3
preflight_issue: fulfillment_submission_not_pending
preflight_issue: fulfillment_provider_submission_present
preflight_issue: letter_not_queueable
```

Those preflight issues are expected for the existing row because it has already
been submitted to Lob test mode. The row is not a candidate for another queue
or submit command.

Known caveat remains: this order proves recipient validation with provider
`lob`; return-address validation is approved but provider `fake`.

## Submission Detail And Provider Inspection

Read-only local submission detail was rerun:

```bash
./snailmail-admin fulfillment submissions detail \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003
```

Observed result summary:

```text
provider: lob
provider_submission_id: ltr_...REDACTED
status: submitted
attempt_count: 0
last_attempt_at: -
next_attempt_at: -
lease_owner: -
lease_expires_at: -
failure_code: -
failure_message: -
operator_note: no manual recovery action is defined for this status
```

Read-only Lob provider inspection was rerun with
`SNAILMAIL_FULFILLMENT_PROVIDER=lob` and live sends disabled:

```bash
./snailmail-admin fulfillment submissions inspect-provider \
  --submission-id fulfill_7a64511a683c4685997fd5081b386003
```

Observed redacted result:

```text
provider_inspection_supported: true
provider_inspection_provider: lob
provider_inspection_lookup_mode: provider_submission_id
provider_inspection_found: true
provider_inspection_match_count: 1
provider_inspection_submission_id: ltr_...REDACTED
provider_inspection_raw_status: rendered
provider_inspection_status: accepted
provider_inspection_checked_at: 2026-06-01T19:06:39Z
provider_inspection_message: found Lob letter by provider submission id
```

This confirms the exact deployed release can inspect existing Lob test-mode
provider state without enabling live sends.

## `submission_unknown` Policy Check

The unknown list command was rerun:

```bash
./snailmail-admin fulfillment unknown list
```

Observed result:

```text
no submission_unknown fulfillment submissions
```

The target release also includes and passes the app/admin tests proving unknown
submissions are provider-reconciliation-first:

```text
TestFulfillmentWorkerDoesNotAutoRetrySubmissionUnknown
TestFulfillmentServiceRecoversUnknownSubmissionAfterReconciliation
TestAdminUnknownReleaseRetryRequiresNoProviderMailConfirmation
TestAdminUnknownReleaseRetryRejectsKnownProviderSubmission
TestAdminUnknownMarkFailedUsesRecoveryBoundary
```

No unknown row was released, retried, or marked failed during this pass.

## Production Lob Webhook And Inspection Posture

The production posture remains prepared but not complete:

```text
POST /webhooks/lob: implemented
LOB_WEBHOOK_SECRET requirement: implemented
signature verification tests: passing at f706dc8
duplicate event handling tests: passing at f706dc8
unsupported signed event handling tests: passing at f706dc8
read-only provider inspection: verified in staging v25
```

Before any live send, production still needs the production Lob account,
billing/postage, webhook URL, webhook secret, signature smoke, duplicate-event
smoke, and unsupported-event smoke checked in the target environment.

## Result

Exact-release staging safety/admin preflight evidence passed for `f706dc8` on
Fly release `v25`.

This pass did not approve live sends. The first live send remains future-gated
as one-shot, batch size `1`, with an operator present, after production Lob
posture, central log retention, exact approval, and stop/rollback ownership are
recorded.

## Remaining Blockers

- production Lob account, billing, postage, webhook, and secret review;
- production webhook signature, duplicate-event, and unsupported-event smoke;
- central worker log collection and retention posture;
- explicit principal/product approval that real physical mail may be submitted;
- first live-send command must be one-shot with batch size `1` and operator
  present;
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS` remains disabled.
