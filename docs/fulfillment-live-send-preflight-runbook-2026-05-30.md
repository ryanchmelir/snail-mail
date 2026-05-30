# Fulfillment Live-Send Preflight Runbook

Date: 2026-05-30
Target release commit: set by operator/approval record.
Status: live sends are not approved.

This runbook defines the exact operator commands to run before requesting a
controlled live Lob pilot. It is a preflight, not an approval record. Do not set
`SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` during this runbook.

## Safety Rules

- Run from the exact commit being requested for approval.
- The final merge/integration owner must fill `EXPECTED_COMMIT` from the actual
  release commit under approval. Do not run this preflight against an older
  slice commit.
- Keep `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false` for every command below.
- Use `set +x` before exporting secrets.
- Do not run the fake-provider worker against the production queue or a
  database containing a real paid pilot submission.
- Keep worker loop mode off. The preflight worker command is one-shot only.
- Stop immediately on any command failure, unexpected queued row, provider
  match, `submission_unknown`, `retry_exhausted`, submit error, or lease
  conflict.
- Redact provider ids and database URLs before copying run notes outside the
  operator environment.

## Required Inputs

Operators need:

- the exact approved release commit;
- a Lob test API key beginning with `test_`;
- a synthetic return name/address for Lob test-mode verification;
- the target deployment database URL for read-only admin checks;
- the pilot fulfillment submission id, when a paid pilot letter has been
  queued but not submitted;
- either routed alert delivery evidence or a written principal/product
  exception accepting log-only alerting for the pilot, using
  `docs/fulfillment-alert-routing-decision.md`;
- validation cost/usage observability evidence or an explicit launch exception.

Set the common shell variables:

```bash
set -euo pipefail
set +x

export EXPECTED_COMMIT="<approved-release-short-sha>"
export PREFLIGHT_DIR="$PWD"
export PREFLIGHT_TS="$(date -u +%Y%m%dT%H%M%SZ)"
export PREFLIGHT_LOG_DIR="${TMPDIR:-/tmp}/snailmail-fulfillment-preflight-$PREFLIGHT_TS"
mkdir -p "$PREFLIGHT_LOG_DIR"
```

The final merge/integration owner must replace
`<approved-release-short-sha>` with the short SHA of the exact release commit
being approved. The `HEAD` check below is intentionally strict so operators do
not accidentally preflight a stale worktree.

## 1. Exact Commit And Quality Bar

```bash
cd "$PREFLIGHT_DIR"

git fetch --all --prune
git rev-parse --short HEAD | tee "$PREFLIGHT_LOG_DIR/commit.txt"
test "$EXPECTED_COMMIT" != "<approved-release-short-sha>"
test "$(git rev-parse --short HEAD)" = "$EXPECTED_COMMIT"
git status --short | tee "$PREFLIGHT_LOG_DIR/git-status.txt"
test ! -s "$PREFLIGHT_LOG_DIR/git-status.txt"

git diff --check 2>&1 | tee "$PREFLIGHT_LOG_DIR/git-diff-check.txt"
go test ./... 2>&1 | tee "$PREFLIGHT_LOG_DIR/go-test.txt"
go test ./internal/app -run 'Test(AddressValidation|ReturnAddress|Fulfillment)' \
  -count=1 -v 2>&1 | tee "$PREFLIGHT_LOG_DIR/go-app-address-fulfillment-smoke.txt"
go vet ./... 2>&1 | tee "$PREFLIGHT_LOG_DIR/go-vet.txt"
```

Stop if the commit differs, the worktree is dirty, or any quality command
fails.

## 2. Lob Test-Mode Submit Verification

This command creates a synthetic Lob test-mode letter. It rejects live keys,
forces live sends off inside the verification path, and does not open storage or
touch queued user letters.

```bash
set +x
export LOB_TEST_API_KEY="test_..."
export PREFLIGHT_RETURN_NAME="Snail Mail"
export PREFLIGHT_RETURN_ADDRESS=$'1 Return Way\nNew York, NY 10001'

SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
LOB_API_KEY="$LOB_TEST_API_KEY" \
SNAILMAIL_RETURN_NAME="$PREFLIGHT_RETURN_NAME" \
SNAILMAIL_RETURN_ADDRESS="$PREFLIGHT_RETURN_ADDRESS" \
go run ./cmd/snailmail-admin fulfillment lob verify-test-submit \
  --confirm-lob-test-mode \
  --idempotency-key "live-preflight-$PREFLIGHT_TS" \
  --timeout-seconds 20 \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/lob-test-submit.txt"
```

Required result:

- `lob_test_submission_verified=true`
- `key_mode: test`
- `live_sends_allowed: false`
- `response_shape_valid: true`
- non-empty `provider_submission_id`
- `raw_status` is one of the allowlisted verification statuses documented in
  `docs/lob-test-mode-fulfillment-verification.md`

Stop if the command fails, reports a live key, reports
`response_shape_valid: false`, or returns an unknown raw status.

## 3. Fake-Provider One-Shot Worker Startup

This verifies the worker can start, validate fake provider configuration, emit
structured outcome logs, and exit in one-shot mode without touching the target
queue. It intentionally uses memory storage.

```bash
SNAILMAIL_STORAGE=memory \
SNAILMAIL_FULFILLMENT_PROVIDER=fake \
SNAILMAIL_FULFILLMENT_ENABLED=true \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
SNAILMAIL_FULFILLMENT_WORKER_LIMIT=1 \
SNAILMAIL_FULFILLMENT_WORKER_OWNER="preflight-$PREFLIGHT_TS" \
go run ./cmd/snailmail-worker \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fake-worker-one-shot.txt"
```

Required result:

```text
fulfillment worker completed claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0
```

Stop if the worker enters loop mode, reports any claimed/submitted/error count,
or reads a non-memory store. Do not point this command at production Postgres.

## 4. Target Admin List Check

These commands inspect the target environment. They should not run migrations
or submit mail.

```bash
set +x
export TARGET_DATABASE_URL="postgres://..."

SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL="$TARGET_DATABASE_URL" \
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
go run ./cmd/snailmail-admin fulfillment submissions list \
  --status pending,submission_unknown,retry_exhausted,failed \
  --limit 50 \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/target-submissions-list.txt"
```

Required result:

- no `submission_unknown`, `retry_exhausted`, or unexpected `failed` rows;
- no unexpected `pending` rows beyond the single intended pilot submission;
- no active lease on the pilot submission;
- no next-attempt schedule that would delay the pilot worker pass.

Stop if the target environment has unresolved unknown/exhausted/failed rows, an
unexpected pending backlog, or any row leased by another worker.

## 5. Pilot Submission Detail

Run this only after the list check identifies the one intended pilot
submission. Leave the value empty and stop if no safe pilot submission exists.

```bash
export PILOT_SUBMISSION_ID="fulfill_..."

SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL="$TARGET_DATABASE_URL" \
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
go run ./cmd/snailmail-admin fulfillment submissions detail \
  --submission-id "$PILOT_SUBMISSION_ID" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/pilot-submission-detail.txt"
```

Required result:

- `status: pending`
- `provider: lob`
- `provider_submission_id: -`
- `attempt_count: 0`
- `next_attempt_at: -`
- `lease_owner: -`
- `failure_code: -`
- operator note says the pending submission is due for worker claim

Stop if the row is not a Lob `pending` submission with no provider id and no
lease.

## 6. Read-Only Provider Inspection

This is a read-only Lob lookup for the pilot row. It does not require or allow
the live-send guard. Use the Lob key for the account/environment being
inspected, but keep `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`.

```bash
set +x
export LOB_READ_API_KEY="test_or_live_key_for_read_only_inspection"

SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL="$TARGET_DATABASE_URL" \
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_PROVIDER=lob \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
LOB_API_KEY="$LOB_READ_API_KEY" \
go run ./cmd/snailmail-admin fulfillment submissions inspect-provider \
  --submission-id "$PILOT_SUBMISSION_ID" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/pilot-provider-inspection.txt"
```

Required result for an unsubmitted pilot row:

- `provider_inspection_supported: true`
- `provider_inspection_provider: lob`
- `provider_inspection_found: false`
- `provider_inspection_match_count: 0`

Stop if provider inspection finds an existing Lob letter. That means the
submission is not safe to release to a worker until provider reconciliation is
complete.

## 7. Non-Command Approval Checks

Record these in the approval request before any live-send pilot:

```text
Exact commit:
Lob test verification log:
Fake worker one-shot log:
Target admin list log:
Pilot submission detail log:
Provider inspection log:
Validation cost/usage observability evidence or exception:
Routed alerting evidence or completed log-only exception:
Principal approver:
Product approver:
Rollback/stop owner:
Live-send window:
```

Do not proceed if validation cost/usage observability and alert routing are not
complete or explicitly excepted by principal/product. For routed alerting, the
target environment must configure `SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook`
and verify delivery to the configured HTTPS endpoint.

## Stop And Rollback Procedure

If any preflight command fails:

1. Leave `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`.
2. Do not start a live worker.
3. Stop any running fulfillment worker loop in the target environment.
4. Preserve the preflight log directory for review.
5. If the fake worker was accidentally pointed at the target database, stop all
   workers, do not retry the affected rows, and inspect every changed
   submission with `fulfillment submissions detail` before remediation.
6. If provider inspection found an existing Lob mailpiece, treat the row as
   provider-reconciliation-first. Do not run `release-retry` until
   reconciliation proves no provider mailpiece exists.
7. If a live Lob submit somehow occurred, stop all workers, record the provider
   id, check whether Lob can still cancel the letter, and escalate immediately
   to principal/product. Real mail may be irreversible.

Successful preflight only makes the system eligible for approval review. The
live-send guard remains disabled until a separate approval record explicitly
authorizes real physical mail.
