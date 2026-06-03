# Fulfillment Lob Test Worker Auto-Submit Staging Readiness - 2026-06-03

Status: implementation ready locally; staging proof blocked pending integrated
deploy and a fresh approved paid order.

This record preserves redacted evidence for the worker-path Lob test-mode
auto-submit slice. It intentionally omits full addresses, letter body text,
checkout URLs, checkout tokens, provider secrets, raw provider IDs, provider
URLs, invite codes, database URLs, screenshots, and PDF bytes.

## Local Implementation

Branch under proof:

```text
branch: codex/fulfillment-worker-lob-test-auto-submit-clean
base: main at 01acc5b
```

Implemented locally:

- `cmd/snailmail-worker` has a staging-safe Lob test worker override:
  `SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED=true`.
- The override permits one-shot Lob test-mode worker runs while
  `SNAILMAIL_FULFILLMENT_ENABLED=false`.
- The override refuses `live_...` Lob keys, refuses
  `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`, and refuses worker loop mode.
- Worker claims are scoped to the configured fulfillment provider, so a Lob
  worker does not lease fake-provider rows.
- Unit coverage proves a pending Lob test-mode submission can be submitted
  through `FulfillmentWorker.RunOnce`.

Local verification:

```text
git diff --check: pass
go test ./...: pass
go vet ./...: pass
```

## Staging Readiness Check

Read-only staging checks were run against `snailmail-staging` release `v39`.

Observed runtime posture:

```text
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_WORKER_OWNER=staging-lob-worker
LOB_API_KEY_MODE=test
```

The deployed `snailmail-worker` binary did not contain
`SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED`, so release `v39` is not the
target release for this fulfillment branch.

Pending queue check:

```text
pending_fulfillment_submissions: none
```

Existing Lob test submissions were already submitted before this slice. They
were not retried or modified for this readiness check.

## Proof Blocker

The requested staging proof was not run because both required inputs were
missing:

- an integrated staging deploy containing this fulfillment branch; and
- a fresh approved paid `mail_order_id` from Web Checkout.

Do not create a paid order or fulfillment submission by direct database edit.
Do not reuse old submitted Lob rows as proof for this slice.

## Next Exact Proof

After integration deploys this branch with the staging Lob test fulfillment
runtime and Web Checkout's paid-order queue boundary:

1. Confirm the deployed worker binary contains
   `SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED`.
2. Use a fresh approved paid `mail_order_id` from Web Checkout.
3. Confirm the order has one pending Lob fulfillment submission or queue exactly
   one pending Lob submission through the explicit one-order queue command.
4. Confirm there is exactly one pending Lob row before any one-shot worker run,
   or let the staging worker loop process the row if that is the approved
   Platform posture for the release.
5. Inspect the explicit submission by id.
6. Inspect Lob provider state by id.

Acceptance evidence should show:

```text
mail_order_id: order_...
fulfillment_submission_id: fulfill_...
fulfillment_submission_provider: lob
before_status: pending
after_status: submitted|accepted
provider_submission_id_present: true
provider_inspection_found: true
provider_inspection_raw_status: rendered|...
provider_inspection_status: submitted|accepted
fulfillment_attempt_count: 1
live_sends_enabled: false
lob_key_mode: test
```

Do not record raw provider IDs, full addresses, letter bodies, checkout URLs,
checkout tokens, provider URLs, secrets, or PDF bytes.
