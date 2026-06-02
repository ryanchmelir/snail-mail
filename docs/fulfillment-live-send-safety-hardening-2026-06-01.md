# Fulfillment Live-Send Safety Hardening - 2026-06-01

Status: code-level safety proof updated; live sends remain disabled.

This record covers the fulfillment-only hardening pass before any controlled
Lob live-send pilot. It does not approve live mail. It does not change
`SNAILMAIL_FULFILLMENT_LIVE_SENDS`, start worker loop mode, or create a new
paid order/submission.

## Scope Result

```text
live_sends_enabled: false
worker_loop_enabled: false
first_live_send_mode: one-shot
first_live_send_batch_size: 1
operator_present_required: true
```

The first live send remains a future one-shot worker operation with
`SNAILMAIL_FULFILLMENT_WORKER_LIMIT=1` and an operator watching the run. Loop
mode remains out of scope for the first live submission.

## Duplicate Worker And Retry Proof

The worker safety model is storage-backed:

- `ClaimFulfillmentSubmissions` writes `lease_owner` and `lease_expires_at`.
- Memory storage claims under its process lock.
- Postgres claims with an atomic `FOR UPDATE SKIP LOCKED` selection/update.
- `MarkFulfillmentSubmissionAttempted` increments `attempt_count` only after a
  worker owns the lease.
- retry scheduling writes `next_attempt_at` and clears the lease.
- `retry_exhausted` is not claimed by workers.

Executable proof:

```text
internal/storage/storetest/storetest.go
- fulfillment claim cannot be claimed again by a second owner while leased
- not-due pending submissions are not claimed
- active pending/submission_unknown/retry_exhausted rows remain unique per letter

internal/app/fulfillment_test.go
- TestFulfillmentWorkerLeasePreventsDuplicateProviderSubmission
- TestFulfillmentWorkerSchedulesPendingRetryWithBackoff
- TestFulfillmentWorkerExhaustsRetryAttemptsForOperatorReview
- TestFulfillmentWorkerInvalidConfigDoesNotClaimOrSchedule
```

The duplicate-worker test starts one worker with a blocking provider, verifies a
second worker claims zero rows while the first lease is active, then verifies
the provider submit count is exactly one.

## Lob Queue Idempotency Proof

One paid order must not create multiple active Lob fulfillment submissions.

Executable proof:

```text
internal/app/fulfillment_test.go
- TestFulfillmentServiceQueuePaidOrderDoesNotCreateSecondActiveLobSubmission
- TestFulfillmentServiceQueuesPaidOrderForConfiguredProvider
- TestFulfillmentServiceQueuePaidOrderBlocksMismatchedActiveSubmission

internal/storage/storetest/storetest.go
- duplicate active fulfillment submissions conflict for pending
- duplicate active fulfillment submissions conflict for submission_unknown
- duplicate active fulfillment submissions conflict for retry_exhausted
```

`TestFulfillmentServiceQueuePaidOrderDoesNotCreateSecondActiveLobSubmission`
proves:

- first explicit Lob queue creates one pending Lob submission;
- a second queue call returns the same row and does not create another;
- once the row has a Lob provider id and is no longer pending, another queue
  attempt is blocked with `ErrFulfillmentQueueBlocked`;
- the returned issues include `fulfillment_submission_not_pending` and
  `fulfillment_provider_submission_present`;
- listing active statuses still returns only the original submission.

## `submission_unknown` Policy

`submission_unknown` remains provider-reconciliation-first. Workers do not
blindly retry unknown rows because the original request may have reached Lob
even when the process did not observe the response.

Executable proof:

```text
internal/app/fulfillment_test.go
- TestFulfillmentServiceAmbiguousProviderFailureDoesNotTerminallyFailLetter
- TestFulfillmentWorkerDoesNotAutoRetrySubmissionUnknown
- TestFulfillmentServiceRecoversUnknownSubmissionAfterReconciliation

cmd/snailmail-admin/main_test.go
- TestAdminUnknownReleaseRetryRequiresNoProviderMailConfirmation
- TestAdminUnknownReleaseRetryRejectsKnownProviderSubmission
- TestAdminUnknownMarkFailedUsesRecoveryBoundary
```

Operational policy:

1. Run local detail for the row.
2. Run read-only provider inspection.
3. If provider inspection or Lob dashboard/logs find a mailpiece, do not
   release the row for retry.
4. Release only with `--confirm-no-provider-mail` after reconciliation proves
   no provider mailpiece exists.
5. Mark failed only after reconciliation proves retry should stop.

## Production Lob Webhook Posture

Production Lob webhook readiness is prepared but not complete.

Code posture:

- `POST /webhooks/lob` exists in `snailmail-api`.
- `LOB_WEBHOOK_SECRET` is required; missing secret returns service unavailable.
- Lob signatures are verified before event parsing.
- unsupported signed events are acknowledged and ignored.
- duplicate event ids are idempotent.
- webhook ingestion updates existing submissions by provider id.

Executable proof:

```text
internal/api/server_test.go
- TestLobWebhookUpdatesFulfillmentSubmission
- TestLobWebhookMarksDuplicateEvents
- TestLobWebhookIgnoresUnsupportedSignedEvents
- TestLobWebhookRejectsInvalidSignature
- TestLobWebhookRequiresSecret

internal/app/lob_fulfillment_test.go
- TestLobFulfillmentProviderParsesSignedWebhook
- TestLobFulfillmentProviderRejectsInvalidSignature
- TestLobFulfillmentProviderIgnoresUnsupportedSignedWebhook
```

Production setup still required before live sends:

```text
LOB_WEBHOOK_SECRET: set in production secret manager
Lob webhook URL: https://stamps.sh/webhooks/lob
Lob webhook event selection: letter lifecycle events only
Signature verification smoke: required
Duplicate signed event smoke: required
Unsupported signed event smoke: required
```

Do not enable live sends merely because the webhook endpoint exists.

## Production Provider Inspection Posture

Provider inspection is read-only and does not require
`SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`.

Operator shape:

```bash
SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL="$TARGET_DATABASE_URL" \
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
LOB_API_KEY="$LOB_READ_API_KEY" \
go run ./cmd/snailmail-admin fulfillment submissions inspect-provider \
  --submission-id "$PILOT_SUBMISSION_ID"
```

Use test credentials in staging. For production, use the production Lob key
only in the production operator environment and redact provider ids before
copying output outside that environment.

Required unsubmitted-pilot result:

```text
provider_inspection_supported: true
provider_inspection_provider: lob
provider_inspection_found: false
provider_inspection_match_count: 0
```

If inspection finds a Lob letter, stop. The pilot row is not safe for worker
submission until provider reconciliation is complete.

## Exact-Release Live-Send Preflight Status

The exact-release live-send preflight was not rerun in this hardening commit
because this slice itself has not yet been integrated and deployed as the next
approved release. During this pass, Fly staging was observed at release `v24`,
but the repository did not contain a merged deploy record mapping that release
to an exact source commit. That means the live-send preflight cannot satisfy
the runbook's strict exact-commit gate yet.

Required next step after integration:

1. Platform records the next deployed release commit and Fly release.
2. Fulfillment reruns `docs/fulfillment-live-send-preflight-runbook-2026-05-30.md`
   against that exact commit.
3. The preflight must keep `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`.
4. The fake worker check must remain one-shot and memory-backed.
5. Any pilot worker command remains future-gated on principal/product approval.

## Remaining Live-Send Blockers

- exact-release live-send preflight after this hardening slice is integrated;
- production Lob account, billing, postage, webhook, and secret review;
- central worker log retention posture;
- production webhook signature and duplicate-event smoke;
- explicit principal/product approval that real physical mail may be
  submitted;
- one-shot pilot command with batch size `1` and operator present.
