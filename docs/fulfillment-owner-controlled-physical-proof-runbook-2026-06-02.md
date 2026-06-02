# Fulfillment Owner-Controlled Physical Proof Runbook - 2026-06-02

Status: prepared, not executed. Live sends remain disabled and unapproved.

This runbook defines the operator path for the first owner-controlled physical
Lob letter proof after the repo-owned deterministic PDF renderer and
`address_placement=top_first_page` test-mode proof are accepted.

It does not approve live mail. Do not run the sealed live execution section
until every prerequisite is complete and the approval record explicitly says
real physical mail may be submitted.

## Scope

Goal: submit exactly one owner-approved live Lob letter to an owner-controlled
recipient address, then inspect the received envelope and paper before any
public live send.

This proof uses:

- deterministic app-generated PDF from `internal/render`;
- Lob Letter API `file=letter.pdf`;
- `address_placement=top_first_page`;
- approved fulfillment request `to` and `from` address fields;
- one-shot worker mode with batch size `1`;
- one explicit paid, validated order/submission.

No renderer implementation is included in this slice. The current preview route
must be proven in staging before this runbook can be executed.

## Non-Negotiable Prerequisites

Do not proceed to the sealed live execution section until all items below are
true and recorded.

- Current preview route staging proof is accepted: the user/operator can inspect
  the exact persisted PDF artifact tied to payment and fulfillment, not a
  terminal approximation.
- Lob test-mode rendered proof is accepted in
  `docs/lob-letter-rendered-proof-2026-06-02.md`.
- Principal engineer signs off on the exact commit and environment.
- Product signs off on the physical proof copy/content, recipient, sender, and
  acceptable outcome criteria.
- Production Lob account, billing, postage, mail-use settings, API key storage,
  and webhook secret posture are reviewed.
- Production webhook endpoint is reachable, signature verification is
  configured, and duplicate/unsupported-event behavior is understood.
- Central log retention is active, or a written exception is signed for this
  one-shot proof.
- Routed fulfillment alerts are active, or a written exception is signed for
  this one-shot proof.
- The proof recipient address is owner-controlled and approved for live mail.
- The proof return address is owner-controlled or principal-approved and matches
  the account return-address approval.
- The target paid order is paid, validated, not superseded, and uses the exact
  rendered artifact the owner approved.
- Exactly one pending Lob fulfillment submission exists for the proof target.
- The target submission has no provider submission id, no lease, no scheduled
  retry delay, no failure fields, and attempt count `0`.
- Read-only provider inspection finds no existing Lob mailpiece for the target
  submission metadata.
- Worker loop remains disabled.

## Required Inputs

Fill these values in the private operator environment. Do not commit full
addresses, body text, checkout URLs, secrets, or raw provider ids.

```bash
set -euo pipefail
set +x

export EXPECTED_COMMIT="<approved-release-short-sha>"
export FLY_APP="<production-app>"
export PROOF_TS="$(date -u +%Y%m%dT%H%M%SZ)"
export PROOF_LOG_DIR="${TMPDIR:-/tmp}/snailmail-owner-physical-proof-$PROOF_TS"
export PROOF_ORDER_ID="<paid-owner-proof-order-id>"
export PROOF_SUBMISSION_ID="<pending-owner-proof-fulfillment-id>"
export PROOF_APPROVAL_RECORD="<private-approval-record-id>"
mkdir -p "$PROOF_LOG_DIR"
```

The integration owner must replace `<approved-release-short-sha>` with the
exact release commit under approval. Stop if any placeholder remains.

## 1. Exact Commit And Local Quality

Run from the exact release worktree.

```bash
test "$EXPECTED_COMMIT" != "<approved-release-short-sha>"
test "$(git rev-parse --short HEAD)" = "$EXPECTED_COMMIT"
git status --short | tee "$PROOF_LOG_DIR/git-status.txt"
test ! -s "$PROOF_LOG_DIR/git-status.txt"

git diff --check 2>&1 | tee "$PROOF_LOG_DIR/git-diff-check.txt"
go test ./... 2>&1 | tee "$PROOF_LOG_DIR/go-test.txt"
go vet ./... 2>&1 | tee "$PROOF_LOG_DIR/go-vet.txt"
```

Stop if the worktree is dirty or any command fails.

## 2. Target Environment Guardrails

This step is read-only. It must show live sends and worker loop disabled.

```bash
flyctl status -a "$FLY_APP" | tee "$PROOF_LOG_DIR/fly-status.txt"
curl -fsS "https://$FLY_APP.fly.dev/healthz" | tee "$PROOF_LOG_DIR/healthz.txt"

flyctl ssh console -a "$FLY_APP" --process-group api \
  --command 'sh -lc "for k in \
    SNAILMAIL_ENV \
    SNAILMAIL_FULFILLMENT_PROVIDER \
    SNAILMAIL_FULFILLMENT_ENABLED \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP \
    SNAILMAIL_FULFILLMENT_ALERT_SINK \
    SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL \
    SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN \
    SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS; do \
      if printenv \"$k\" >/dev/null 2>&1; then \
        case \"$k\" in *TOKEN*|*URL*) echo \"$k=set\" ;; \
        *) printf \"%s=%s\n\" \"$k\" \"$(printenv \"$k\")\" ;; esac; \
      else echo \"$k=missing\"; fi; \
    done; \
    case \"${LOB_API_KEY:-}\" in live_*) echo LOB_API_KEY_MODE=live;; \
      test_*) echo LOB_API_KEY_MODE=test;; \"\") echo LOB_API_KEY_MODE=missing;; \
      *) echo LOB_API_KEY_MODE=unknown;; esac"' \
  2>&1 | tee "$PROOF_LOG_DIR/env-guardrails.txt"
```

Required result before approval:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
```

Stop if worker loop is enabled. Stop if live sends are already enabled before
the sealed execution window.

## 3. Preview Route Evidence

Attach the accepted staging proof for the exact PDF preview route to the private
approval record. The proof must show:

- the route serves the exact persisted rendered artifact bytes tied to the order
  and payment;
- the response is short-lived and `Cache-Control: no-store`;
- full addresses and body text are not copied into shared notes;
- the owner inspected the exact PDF before payment/fulfillment approval;
- the artifact hash and page count match the order and fulfillment submission.

Do not run a physical proof without this preview-route evidence.

## 4. Owner Proof Order Detail

This command is read-only and keeps live sends off.

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command "sh -lc 'cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin payments orders detail \
      --order-id \"$PROOF_ORDER_ID\"'" \
  2>&1 | tee "$PROOF_LOG_DIR/order-detail.txt"
```

Required result:

- order status is paid;
- payment attempt status is paid;
- rendered artifact id/hash/page count match the payment/order;
- recipient validation is approved;
- return-address validation is approved;
- output does not print full addresses, body text, checkout URLs, or raw
  provider ids.

Stop if the order is not paid, validation is not approved, or the artifact does
not match.

## 5. Submission Detail

This command is read-only and keeps live sends off.

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command "sh -lc 'cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment submissions detail \
      --submission-id \"$PROOF_SUBMISSION_ID\"'" \
  2>&1 | tee "$PROOF_LOG_DIR/submission-detail.txt"
```

Required result:

```text
status: pending
provider: lob
provider_submission_id: -
attempt_count: 0
next_attempt_at: -
lease_owner: -
failure_code: -
```

Stop if the row is not a pending Lob row with no provider id and no lease.

## 6. Read-Only Provider Inspection

This command is read-only and keeps live sends off. It may use the production
Lob key for read-only lookup, but it must not run the worker or submit mail.

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command "sh -lc 'cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_PROVIDER=lob \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment submissions inspect-provider \
      --submission-id \"$PROOF_SUBMISSION_ID\"'" \
  2>&1 | tee "$PROOF_LOG_DIR/provider-inspection-before.txt"
```

Required result:

```text
provider_inspection_supported: true
provider_inspection_provider: lob
provider_inspection_found: false
provider_inspection_match_count: 0
```

Stop if Lob already has a mailpiece for this submission. Treat that as
provider-reconciliation-first.

## 7. Attention-State List Check

This command is read-only and keeps live sends off.

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command 'sh -lc "cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment submissions list \
      --status pending,submission_unknown,retry_exhausted,failed \
      --limit 50"' \
  2>&1 | tee "$PROOF_LOG_DIR/submissions-list-before.txt"
```

Required result:

- no `submission_unknown` rows;
- no `retry_exhausted` rows;
- no unexpected failed rows;
- exactly one pending Lob row exists, and it is `PROOF_SUBMISSION_ID`;
- no other pending fulfillment row exists.

Stop on unresolved attention states.

## 8. Approval Record

Complete this record before the sealed live execution section. Store the full
record privately. Shared docs must use redacted ids and must not include full
addresses or body text.

```text
Physical proof approval status: APPROVED / NOT APPROVED
Date:
Exact commit:
Environment:
Fly release:
Principal approver:
Product approver:
Operator:
Stop/rollback owner:
Owner-controlled recipient confirmed: yes/no
Owner-controlled return address confirmed: yes/no
Preview route staging proof accepted: yes/no
Lob test-mode rendered proof accepted: yes/no
Production Lob account/webhook/secret posture accepted: yes/no
Central log retention active or exception signed: yes/no
Routed alerts active or exception signed: yes/no
Paid order id redacted:
Fulfillment submission id redacted:
Rendered artifact hash:
Page count:
Approved live-send window:
Statement: This approval explicitly authorizes one real physical Lob letter.
```

Do not continue unless the approval status is `APPROVED` and the statement
explicitly authorizes one real physical Lob letter.

## 9. Sealed Live Execution Section

Do not run this section while preparing the runbook. Run it only in the approved
live-send window, with the operator and stop/rollback owner present.

The command uses a one-shot worker, batch size `1`, live sends enabled only for
this process invocation, and loop mode disabled.

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command "sh -lc 'cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_PROVIDER=lob \
    SNAILMAIL_FULFILLMENT_ENABLED=true \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=true \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    SNAILMAIL_FULFILLMENT_WORKER_LIMIT=1 \
    SNAILMAIL_FULFILLMENT_WORKER_OWNER=\"owner-physical-proof-$PROOF_TS\" \
    ./snailmail-worker'" \
  2>&1 | tee "$PROOF_LOG_DIR/live-worker-one-shot.txt"
```

Required result:

- worker exits after one pass;
- exactly one submission is claimed;
- exactly one Lob submission is recorded;
- no `submission_unknown`;
- no retry scheduling;
- no retry exhaustion;
- no lease conflicts;
- no broad queue sweep;
- no loop mode.

Stop immediately if any result differs.

## 10. Immediate Post-Submit Checks

Run these after the one-shot worker exits.

```bash
flyctl ssh console -a "$FLY_APP" --process-group api \
  --command "sh -lc 'cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment submissions detail \
      --submission-id \"$PROOF_SUBMISSION_ID\"'" \
  2>&1 | tee "$PROOF_LOG_DIR/submission-detail-after.txt"

flyctl ssh console -a "$FLY_APP" --process-group api \
  --command "sh -lc 'cd /app && \
    SNAILMAIL_RUN_MIGRATIONS=false \
    SNAILMAIL_FULFILLMENT_PROVIDER=lob \
    SNAILMAIL_FULFILLMENT_ENABLED=false \
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
    ./snailmail-admin fulfillment submissions inspect-provider \
      --submission-id \"$PROOF_SUBMISSION_ID\"'" \
  2>&1 | tee "$PROOF_LOG_DIR/provider-inspection-after.txt"
```

Required result:

- local status is `submitted` or `accepted`, depending on Lob response/webhook
  timing;
- provider submission id is present locally but redacted from shared notes;
- provider inspection finds exactly one Lob letter;
- `address_placement=top_first_page` is present in provider evidence where
  available;
- no duplicate provider match exists.

Then inspect logs and alerts for the worker run, provider response, and webhook
timeline. Keep shared notes redacted.

## 11. Physical Receipt Inspection

When the owner-controlled letter arrives, inspect the envelope and paper before
public live send.

Envelope checks:

- recipient address appears in the window cleanly;
- return address appears in the expected location;
- barcode and postal markings are legible;
- no private body text is visible through the envelope window;
- envelope is not damaged in a way that affects deliverability assessment.

Paper checks:

- page count matches the artifact and provider record;
- body starts below the top address/window/barcode area;
- no body content is covered by Lob-added address or barcode content;
- recipient address is not duplicated in the letter body;
- sender/return address is not hand-composed into the letter body;
- typography is readable at normal scale;
- wrapping, pagination, margins, and folding look acceptable;
- no hidden operator metadata, checkout URLs, provider ids, or internal ids are
  visible in the body.

Record pass/fail privately. Shared evidence may include redacted summary only.
Do not share full-address photos or body text unless principal/product
explicitly approves a private evidence location.

## Stop Conditions

Stop and escalate immediately if any of these occur:

- live worker claims more than one row;
- worker loop starts;
- provider submission id appears before the approved worker pass;
- provider inspection finds more than one Lob letter;
- submission enters `submission_unknown`;
- submission enters `retry_exhausted`;
- webhook signature verification fails;
- routed alert delivery fails without an approved exception;
- logs include full addresses, letter body, checkout URLs, secrets, or raw
  provider ids in a shared channel;
- received mail has address-window overlap, covered body text, duplicated
  recipient address in the body, unreadable typography, wrong page count, or
  unapproved sender/return address.

If a stop condition occurs after Lob submission, preserve local and provider
state, check whether Lob cancellation is still possible, and treat the incident
as real mail exposure.

## Shared Handoff Template

```text
Physical proof status: NOT RUN / PASSED / FAILED
Commit:
Environment:
Fly release:
Order id: redacted
Fulfillment submission id: redacted
Provider id: redacted
Artifact hash:
Page count:
address_placement: top_first_page
Worker mode: one-shot
Worker limit: 1
Live sends enabled only during approved command: yes/no
Provider inspection: none / one / multiple
Webhook received: yes/no
Envelope inspection: pass/fail/not received
Paper inspection: pass/fail/not received
Stop conditions hit:
Remaining blockers:
```
