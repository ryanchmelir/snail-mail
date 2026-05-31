# Fulfillment Fake-Provider Paid-Letter Preflight Plan

Date: 2026-05-30
Status: historical plan; not the current staging proof.
Target release commit: set by operator/approval record.

This plan defines the staging-safe fulfillment preflight for the first paid
letter path using the fake provider. It does not approve Lob live sends, does
not submit live Lob mail, and does not start the worker loop.

Update 2026-05-31: the current staging proof path has moved to Lob test mode so
provider integration is visible in Lob's dashboard/logs while live sends remain
disabled. Use
`docs/fulfillment-lob-test-paid-order-preflight-runbook-2026-05-31.md` for the
current preflight.

## Prerequisite Evidence

Use the accepted staging paid-state proof as the prerequisite:

```text
docs/staging-stripe-checkout-webhook-proof-success-2026-05-30.md
```

That proof established:

- public SSH/TUI checkout creation worked against Fly staging;
- `/pay/<token>` redirected to Stripe hosted Checkout in test mode;
- signed Stripe webhooks advanced the legacy payment intent to `succeeded`;
- dual-write `mail_orders` and `payment_attempts` converged to `paid`;
- the TUI converged to `Payment received` / `Payment: paid`; and
- fulfillment stayed disabled, live sends stayed disabled, and worker loop
  stayed disabled.

This evidence proves paid state only. It does not prove that a fulfillment
submission exists, that the paid order is safe to fulfill, or that a worker can
touch the staging queue.

## Safety Rules

- Keep `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false` for every command.
- Do not set `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`.
- Do not configure `SNAILMAIL_FULFILLMENT_PROVIDER=lob` for this preflight.
- Do not use a Lob API key or Lob live-send config.
- Keep `SNAILMAIL_FULFILLMENT_WORKER_LOOP=false`.
- Do not run any worker command unless the target queue has exactly one
  operator-approved due `pending` submission and it matches the paid order and
  rendered artifact under inspection.
- Use batch size `1` and one-shot worker mode only.
- Stop on any unexpected `pending`, `submission_unknown`, `retry_exhausted`, or
  `failed` submission.
- Redact database URLs, provider ids, checkout tokens, full addresses, and
  letter contents in run notes.

## Operator Variables

Set these in the operator shell before collecting evidence:

```bash
set -euo pipefail
set +x

export EXPECTED_COMMIT="<approved-release-short-sha>"
export FLY_APP="snailmail-staging"
export FLY_PROCESS_GROUP="api"
export PREFLIGHT_TS="$(date -u +%Y%m%dT%H%M%SZ)"
export PREFLIGHT_LOG_DIR="${TMPDIR:-/tmp}/snailmail-fake-fulfillment-preflight-$PREFLIGHT_TS"
mkdir -p "$PREFLIGHT_LOG_DIR"
```

The integration owner must replace `<approved-release-short-sha>` with the
exact release commit under approval. Do not run this preflight against a stale
historical slice commit.

Confirm the local operator checkout and record the Fly release/image that the
deployment owner maps to the same commit:

```bash
git rev-parse --short HEAD | tee "$PREFLIGHT_LOG_DIR/local-commit.txt"
test "$EXPECTED_COMMIT" != "<approved-release-short-sha>"
test "$(git rev-parse --short HEAD)" = "$EXPECTED_COMMIT"
git status --short | tee "$PREFLIGHT_LOG_DIR/git-status.txt"
test ! -s "$PREFLIGHT_LOG_DIR/git-status.txt"

flyctl releases -a "$FLY_APP" --image | tee "$PREFLIGHT_LOG_DIR/fly-release.txt"
```

If the deployed image or release cannot be tied to `EXPECTED_COMMIT`, stop and
have the integration owner provide the exact target release record.

## 1. Confirm Staging Guardrails

```bash
flyctl status -a "$FLY_APP" | tee "$PREFLIGHT_LOG_DIR/fly-status.txt"
curl -fsS "https://$FLY_APP.fly.dev/healthz" | tee "$PREFLIGHT_LOG_DIR/healthz.txt"
```

Check guard env without printing secrets:

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command 'sh -lc "for k in SNAILMAIL_FULFILLMENT_ENABLED SNAILMAIL_FULFILLMENT_LIVE_SENDS SNAILMAIL_FULFILLMENT_WORKER_LOOP SNAILMAIL_FULFILLMENT_PROVIDER SNAILMAIL_PAYMENT_PROVIDER; do if printenv \"$k\" >/dev/null 2>&1; then printf \"%s=%s\n\" \"$k\" \"$(printenv \"$k\")\"; else echo \"$k=missing\"; fi; done"'
```

Required result:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_PAYMENT_PROVIDER=stripe
```

`SNAILMAIL_FULFILLMENT_PROVIDER` may be missing or `fake`. Stop if it is `lob`
for the staging app-level environment.

## 2. Reconfirm Paid-State Consistency

Run the existing read-only admin consistency commands:

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run --limit 25"' \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/order-attempt-backfill-dry-run-limit25.txt"

flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run"' \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/order-attempt-backfill-dry-run-full.txt"
```

Required result:

- `issues: 0`;
- `orders_to_create: 0`;
- `orders_to_update: 0`;
- `attempts_to_create: 0`;
- `attempts_to_update: 0`; and
- no apply run.

This verifies structural order/attempt parity. It does not show one specific
paid order, rendered artifact, or fulfillment submission.

## 3. Required Paid Order And Artifact Detail

Before any fake worker pass, after Section 4 identifies the single target
submission, an operator must capture a read-only detail report that ties the
target row together:

```text
letter_id
mail_order_id
mail_order_status=paid
paid_attempt_id
payment_attempt_status=paid
payment_provider=stripe
rendered_artifact_id
rendered_artifact_hash
rendered_artifact_page_count
fulfillment_submission_id
fulfillment_submission_status=pending
fulfillment_submission_provider=fake
recipient_validation_id
return_validation_id or approved sender profile reference
```

Run:

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders detail --submission-id \"$FULFILLMENT_SUBMISSION_ID\"'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/payment-order-detail.txt"
```

Required result:

- `payment_order_detail=true`;
- `mail_order_status: paid`;
- `payment_attempt_status: paid`;
- `payment_provider: stripe`;
- `payment_intent_status: succeeded`;
- `payment_intent_artifact_match: true`;
- `artifact_matches_order: true`;
- `artifact_matches_submission: true`;
- `fulfillment_submission_status: pending`;
- `fulfillment_submission_provider: fake`;
- `fulfillment_provider_submission_id_present: false`;
- `fulfillment_attempt_count: 0`;
- `recipient_validation_approved: true`;
- `return_validation_approved: true`;
- `ready_for_fake_paid_preflight: true`; and
- `preflight_issue_count: 0`.

The command must not print addresses, names, letter bodies, preview lines,
checkout URLs, raw Stripe provider ids, or Lob provider ids. Stop if any
`preflight_issue` is present.

## 4. Inspect Fulfillment Queue

Run this read-only queue list:

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 50"' \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fulfillment-submissions-list.txt"
```

Required result before a fake-provider one-shot:

- exactly one due `pending` row;
- provider is `fake`;
- `provider_submission_id` is `-`;
- no lease owner;
- no future `next_attempt_at`;
- no `submission_unknown`;
- no `retry_exhausted`; and
- no unexpected `failed` rows.

If there are zero rows, this preflight remains unexecuted. If there is more
than one due `pending` row, do not run a worker.

Inspect the single target row:

```bash
export FULFILLMENT_SUBMISSION_ID="fulfill_..."
test "$FULFILLMENT_SUBMISSION_ID" != "fulfill_..."

flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions detail --submission-id \"$FULFILLMENT_SUBMISSION_ID\"'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fulfillment-submission-detail-before.txt"
```

Required detail result:

- `status: pending`;
- `provider: fake`;
- `provider_submission_id: -`;
- `attempt_count: 0`;
- `next_attempt_at: -`;
- `lease_owner: -`; and
- `operator_note: pending submission is due for worker claim`.

Then run Section 3 and stop unless the paid order, paid attempt, rendered
artifact, address-validation metadata, and fulfillment submission all match.

## 5. Fake Provider Inspection

Fake-provider inspection is read-only and should find no submitted fake
mailpiece before the worker run:

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_PROVIDER=fake SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions inspect-provider --submission-id \"$FULFILLMENT_SUBMISSION_ID\"'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fake-provider-inspection-before.txt"
```

Required result:

- provider inspection is supported;
- provider is `fake`;
- found is `false`; and
- match count is `0`.

Stop if inspection finds an existing provider submission.

## 6. One-Shot Fake Worker, Only If Safe

Run this only after Sections 1-5 are green and the target row has been approved
in the operator record. This command enables fulfillment only for one fake
provider worker pass, keeps live sends disabled, and keeps loop mode off.

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && unset LOB_API_KEY && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_PROVIDER=fake SNAILMAIL_FULFILLMENT_ENABLED=true SNAILMAIL_FULFILLMENT_LIVE_SENDS=false SNAILMAIL_FULFILLMENT_WORKER_LOOP=false SNAILMAIL_FULFILLMENT_WORKER_LIMIT=1 SNAILMAIL_FULFILLMENT_WORKER_OWNER=fake-paid-preflight-$PREFLIGHT_TS ./snailmail-worker'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fake-worker-one-shot.txt"
```

Required result:

```text
fulfillment worker completed claimed=1 submitted=1 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0
```

Stop and preserve logs if the worker reports any unknown, exhausted retry,
failed, skipped, lease conflict, submit error, or any claimed count other than
`1`.

## 7. Post-Run Checks

Re-run detail and fake provider inspection:

```bash
flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions detail --submission-id \"$FULFILLMENT_SUBMISSION_ID\"'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fulfillment-submission-detail-after.txt"

flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command "sh -lc 'cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_PROVIDER=fake SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions inspect-provider --submission-id \"$FULFILLMENT_SUBMISSION_ID\"'" \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fake-provider-inspection-after.txt"

flyctl ssh console -a "$FLY_APP" --process-group "$FLY_PROCESS_GROUP" \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 50"' \
  2>&1 | tee "$PREFLIGHT_LOG_DIR/fulfillment-submissions-list-after.txt"
```

Required post-run result:

- target submission status is `submitted`;
- provider submission id is present but redacted outside the operator record;
- `attempt_count: 1`;
- no lease remains;
- provider inspection finds exactly one fake submission for the target; and
- no new pending, unknown, retry-exhausted, or failed rows appear.

## Stop And Rollback

If anything unexpected happens:

1. Do not rerun the worker.
2. Confirm `SNAILMAIL_FULFILLMENT_ENABLED=false` and
   `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false` in the staging app environment.
3. Keep worker loop disabled.
4. Preserve the preflight log directory.
5. Run `fulfillment submissions detail` for the affected row.
6. Run `fulfillment submissions inspect-provider` with `fake`.
7. Escalate with the redacted submission id, letter id, status, attempt count,
   failure fields, and worker summary.

There is no Lob rollback because this preflight must never call Lob.

## Remaining Before Lob Live Sends

Even after a successful fake-provider paid-letter preflight, Lob live sends
remain blocked on:

- exact-release Lob test-mode verification;
- exact-release routed alert smoke in the target environment;
- exact-release address-validation usage/cost check;
- dedicated paid order/artifact admin detail or an approved redacted
  replacement report;
- production Lob account, webhook, secret, and billing review;
- central log retention posture;
- one-shot live pilot plan with batch size `1`;
- explicit principal approval; and
- explicit product approval that real physical mail may be submitted.

`SNAILMAIL_FULFILLMENT_LIVE_SENDS` must stay `false` until the approval record
explicitly authorizes live mail for the exact release and pilot scope.
