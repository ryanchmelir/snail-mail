# Payment Read-Model Flip Plan - 2026-05-30

Status: design and rollout plan only. This slice does not flip runtime reads,
change `/pay/{token}` behavior, run `--apply`, enable fulfillment, or add web
account/marketing surfaces.

## Current Staging Evidence

The latest accepted staging proof is preserved in
`docs/staging-stripe-checkout-webhook-proof-success-2026-05-30.md`.

Accepted evidence:

- Public SSH reached the Go/Wish TUI through
  `snailmail-staging.fly.dev:23234`.
- The TUI created a fresh first-party
  `https://snailmail-staging.fly.dev/pay/<redacted-token>` checkout link.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout in test mode.
- Stripe Checkout completed as paid and returned to
  `/pay/<redacted-token>/success`.
- The first-party return page showed `Payment Received`.
- Stripe delivered signed webhook payloads to
  `https://snailmail-staging.fly.dev/webhooks/stripe`.
- The app recorded `checkout.session.completed` and
  `payment_intent.succeeded` payment events after signature verification.
- The legacy `payment_intents` row converged to `succeeded`.
- The dual-write `payment_attempts` row and `mail_orders` row converged to
  `paid`.
- TUI refresh showed `Payment received` / `Payment: paid`.
- Reopening the first-party `/pay/<redacted-token>` returned the paid page with
  `Cache-Control: no-store` and did not redirect to Stripe.

Staging target recorded by that proof:

```text
Fly app: snailmail-staging
Org slug: stamps-sh
Fly release ID: p2xOXzMKKYnx1CGKjwmPRle9
Release version: 8
Release created: 2026-05-30T22:30:45Z
Backup ID: backup_1780173421_b0b7edea69682a3e
Stripe mode: test
Fulfillment enabled: false
Live sends: false
```

Post-proof order/attempt dry-run result:

```text
mode: dry-run
payment_intents_scanned: 2
groups_scanned: 2
orders_existing: 2
orders_to_create: 0
orders_to_update: 0
attempts_existing: 2
attempts_to_create: 0
attempts_to_update: 0
issues: 0
```

The older `requires_action` / `open` staging rows came from the previous proof
before the Stripe webhook endpoint existed. They are useful retry-history test
data, but they are not acceptance evidence for paid webhook convergence.

## Scope

The controlled flip should move payment read models from legacy
`payment_intents` to `mail_orders` plus `payment_attempts` after parity is
proved. It should preserve the small checkout bridge surface:

- SSH/TUI checkout creation and payment status.
- `/pay/{token}`, `/pay/{token}/success`, and `/pay/{token}/cancel` bridge
  pages.
- Stripe webhook ingestion and API payment return behavior.
- Admin/operator audit commands.

Out of scope for this flip:

- Marketing pages, account website pages, public receipts, or web login.
- Fulfillment enablement, live sends, or fulfillment worker behavior changes.
- Dropping or rewriting legacy `payment_intents`, `checkout_links`, or
  `payment_events`.
- Running `snailmail-admin payments order-attempts backfill --apply` without a
  separate reviewed apply approval.

## Current Legacy Dependencies

Runtime reads are still legacy-backed even though checkout creation and Stripe
webhooks dual-write order/attempt records.

Application services:

- `PaymentStatusService.GetPayment` reads `store.GetPaymentIntent`, then builds
  `PaymentStatusView` from the legacy intent.
- `PaymentStatusService.ListPayments` reads `store.ListPaymentIntents` and
  returns payment history ordered from legacy rows.
- `PaymentStatusService.GetLatestOpenPayment` scans the legacy-backed list for
  a refreshable checkout URL.
- `PaymentStatusService.GetCheckoutAttemptHistory` starts from one legacy
  payment intent, lists sibling legacy payment intents for the same
  user/letter/artifact, and derives attempt count, current attempt, paid
  attempt, retryable attempt, and superseded state.
- `PaymentStatusView`, `CheckoutAttemptView`, and `CheckoutAttemptHistory`
  still expose `PaymentIntentID` values as the attempt identity consumed by
  TUI/API code.
- `CheckoutService.RetryPaymentIntentForUser` and
  `CheckoutCoordinator.RetryCheckout` accept a legacy payment intent ID. This
  keeps provider details out of the TUI and must stay stable through the first
  flip.

API and checkout bridge:

- `/pay/{token}` resolves a `CheckoutLink` keyed to a legacy
  `payment_intent_id`.
- `/pay/{token}`, `/pay/{token}/success`, and `/pay/{token}/cancel` consult the
  legacy-backed `PaymentStatusService` before redirecting or rendering paid,
  canceled, expired, or superseded bridge pages.
- `checkout_links` still store `payment_intent_id`; they do not yet have an
  explicit `payment_attempt_id`.
- Stripe return pages remain non-authoritative. Webhooks/provider state remain
  authoritative.

Webhook and event ingestion:

- `PaymentWebhookService` resolves provider references to legacy
  `payment_intents`, records `payment_events` against a legacy payment intent
  ID, updates the legacy status, then syncs the matching `PaymentAttempt` and
  `MailOrder`.
- `payment_events` still carry `payment_intent_id`.

TUI:

- The checkout view displays `PaymentStatusView.Presentation`, including the
  first-party short checkout URL, attempt count, paid/canceled/expired state,
  and retry copy.
- Manual refresh calls `PaymentStatusService.GetPayment`.
- Reconnect/resume calls `PaymentStatusService.GetLatestOpenPayment`.
- Recent mail/account history calls `PaymentStatusService.ListPayments`.
- `p retry payment` calls `CheckoutService.RetryPaymentIntentForUser` with the
  selected legacy payment intent ID.

Admin:

- `snailmail-admin payments order-attempts backfill` audits legacy
  `payment_intents` into order/attempt records.
- There is not yet a read-parity admin command that compares user-facing
  payment views from both read models.

Fulfillment:

- Fulfillment remains legacy payment-intent keyed. It selects paid legacy
  payment intents for letters, stores `PaymentIntentID` on submissions, and
  includes payment intent IDs in fulfillment idempotency keys.
- Fulfillment read migration is a separate, later coordination point and is not
  part of this payment read-model flip.

## Target Read Model

`MailOrder` is the durable business object for an approved rendered letter at
a quoted price. It owns the order payment status, current attempt pointer, paid
attempt pointer, immutable letter/artifact/price snapshot, receipt email, and
address-validation snapshot references.

`PaymentAttempt` is one provider checkout attempt under an order. It owns the
Stripe Checkout Session reference, Stripe PaymentIntent reference, first-party
checkout link relationship, attempt number, retry/supersession audit fields,
provider status, failure details, expiry, and paid/failed/canceled timestamps.

The target payment read service should read from order/attempt records while
preserving the current app-facing contract until TUI/API callers are migrated:

- List payment history by `MailOrder` for a user, showing the current/latest
  attempt and paid attempt.
- Fetch one payment status by either legacy `PaymentIntentID` or new
  `PaymentAttemptID` during the compatibility period.
- Resolve the latest open/current attempt for reconnect/resume.
- Build attempt history from all `PaymentAttempt` rows under one `MailOrder`.
- Suppress checkout URLs when the order is paid or the attempt is no longer the
  current open attempt.
- Keep return pages non-authoritative: browser success/cancel can refresh
  status, but only provider/webhook state marks an order paid.

Compatibility shape:

- Add `OrderID` and `AttemptID` fields to app read models before removing
  `PaymentIntentID`.
- Keep `PaymentIntentID` populated while legacy tables remain the compatibility
  index for checkout links, payment events, and TUI retry commands.
- Keep `RetryPaymentIntentForUser` available until a new
  `RetryPaymentAttemptForUser` path is wired and TUI callers are migrated.

State mapping:

| Order state | Attempt state | Read-model result |
| --- | --- | --- |
| `paid` | `paid` | paid, no retry, no provider redirect |
| `payment_processing` | `processing` | processing, no new retry until provider settles |
| `payment_required` | `open` current attempt | waiting/requires action, checkout URL visible |
| `payment_required` | `failed` | failed, retry allowed |
| `payment_required` | `canceled` | canceled, retry allowed |
| `payment_required` | `expired` | expired, retry allowed |
| `payment_required` | `superseded` | superseded/stale, redirect suppressed |
| `cancelled` | any unpaid terminal attempt | canceled, retry only if product explicitly allows reopening |
| `refunded` | `paid` or later refund event | paid/refunded surface, no checkout redirect |

## Affected Surfaces

TUI/API surfaces that must get parity tests before a flip:

- Fresh checkout review and first-party short checkout URL display.
- Payment wait screen refresh and polling.
- Reconnect/resume to the latest open checkout.
- Recent mail/account payment history.
- Order detail retry action from account history.
- Retry after failed, canceled, expired, or superseded attempt.
- Paid state lockout after webhook success.
- `/pay/{token}` redirect before payment.
- `/pay/{token}` paid page after webhook success.
- `/pay/{token}/success` and `/pay/{token}/cancel` bridge pages.
- Stripe webhook idempotency for `checkout.session.completed`,
  `payment_intent.succeeded`, and terminal failure/cancel/expire events.

Admin/operator surfaces:

- Existing backfill dry-run/apply command.
- A new parity/audit report should be added before runtime flip. It should
  compare legacy-backed and order/attempt-backed `PaymentStatusView` output,
  not just raw table consistency.
- Existing staging proof and backfill run records should continue redacting
  invite codes, checkout tokens, raw Stripe URLs, addresses, and letter
  content.

Fulfillment surfaces intentionally not flipped here:

- Fulfillment submission creation.
- Fulfillment idempotency keys.
- Worker polling or live-send posture.
- Lob submission or webhook behavior.

## Required Implementation Slices

1. Add an order/attempt-backed payment status reader behind an explicit runtime
   setting, defaulting to legacy reads.
2. Add any missing storage queries needed for efficient order/attempt reads,
   such as list orders by user and lookup order/attempt by legacy payment
   intent compatibility key.
3. Extend app read models with `OrderID` and `AttemptID` while preserving
   `PaymentIntentID` for compatibility.
4. Add parity tests that run legacy and order/attempt readers against the same
   fixtures for fresh checkout, paid webhook, failed/canceled/expired attempt,
   retry/superseded links, and reconnect/latest-open behavior.
5. Add an admin parity/audit command or mode that compares legacy read output
   with order/attempt read output in dry-run/report form.
6. Deploy staging in shadow mode: compute both read models, serve legacy, and
   report mismatches without changing user-visible behavior.
7. Flip staging reads only after shadow parity and backfill criteria are met.
8. Flip production/beta reads only after staging acceptance, approval, and a
   tested rollback path.

Do not create schema changes in the flip slice unless the missing query or
compatibility key is reviewed as part of that slice. In particular,
`checkout_links` and `payment_events` can remain legacy-keyed during the first
read flip if compatibility reads remain complete and audited.

## Backfill And Dry-Run Requirements

Before any environment flips runtime reads:

- Capture the target release commit and database backup/snapshot ID.
- Run limited dry-run:

  ```text
  snailmail-admin payments order-attempts backfill --dry-run --limit 25
  ```

- Run full dry-run:

  ```text
  snailmail-admin payments order-attempts backfill --dry-run
  ```

- Preserve the redacted report.
- Require `issues: 0` unless a warning-only issue is explicitly reviewed and
  accepted.
- Require dry-run created/updated counters to remain zero.
- If `orders_to_create`, `orders_to_update`, `attempts_to_create`, or
  `attempts_to_update` are nonzero, do not flip reads. Decide separately
  whether `--apply` is allowed under `docs/order-attempt-backfill-rollout.md`.
- If `--apply` is ever approved, rerun full dry-run afterward and require zero
  pending creates/updates before read-model flip approval.

The successful staging proof currently satisfies dry-run consistency for the
two existing staging checkout rows. It does not by itself approve a production
or beta read flip.

## Stop-The-Line Conditions

Stop the flip and keep legacy reads if any of these occur:

- Backfill dry-run exits nonzero.
- Dry-run has `error` severity issues.
- Dry-run mode reports actual created or updated row counters.
- Payment row counts differ from the expected target shape without explanation.
- Admin parity/audit reports a mismatch in paid state, current attempt, paid
  attempt, retryable attempt, checkout URL visibility, provider reference
  binding, or attempt count.
- A paid order still exposes an unpaid checkout redirect.
- A stale/superseded token redirects to Stripe.
- A Stripe webhook is delivered but no signed `payment_events` row is recorded.
- Legacy status and order/attempt status disagree after webhook retry settles.
- TUI refresh differs from `/pay` page state for the same checkout.
- Fulfillment starts seeing new order/attempt reads before its own migration is
  reviewed.
- Operators cannot identify the release, environment, database target, or
  backup ID used for the run.

## Rollback Posture

The first runtime flip should be a read-path switch only:

- Keep forward dual-write enabled.
- Keep legacy `payment_intents` updated by checkout creation, retries, and
  webhooks.
- Keep `checkout_links` and `payment_events` legacy compatibility fields.
- Keep the old legacy reader callable behind the runtime setting.
- Do not drop columns, tables, indexes, or provider references.

Rollback should be:

1. Change the payment read setting back to legacy.
2. Redeploy or restart the affected process groups.
3. Preserve the parity/audit report that triggered rollback.
4. Rerun backfill dry-run and webhook/payment state inspection.
5. Fix the reader or dual-write sync before attempting another flip.

Because this plan only flips reads, a database restore should be a last resort.
If order/attempt rows are wrong but legacy rows are correct, leave the new rows
unused, repair through a reviewed backfill/sync fix, and rerun dry-run.

## Observability And Support Checks

Minimum checks before and during staging flip:

- Counts by legacy `payment_intents.status`.
- Counts by `mail_orders.status`.
- Counts by `payment_attempts.status`.
- Current-attempt and paid-attempt pointer validity.
- Active attempt uniqueness per order.
- Paid attempt uniqueness per order.
- Checkout links with paid/superseded/expired attempts.
- Provider reference coverage for Checkout Session and Stripe PaymentIntent.
- Signed `payment_events` count and latest event age.
- Stripe webhook delivery success and retry status.
- TUI refresh state for latest open and latest paid checkout.
- `/pay` response status, `Cache-Control: no-store`, and redirect/no-redirect
  behavior.
- Admin parity/audit mismatch counts.

Support should be able to answer these questions from redacted IDs and
operator reports:

- Which order owns this letter/artifact/price snapshot?
- Which attempt is current?
- Which attempt, if any, is paid?
- Which token belongs to the current attempt?
- Why is a token not redirecting?
- Which signed Stripe events were recorded?
- Is the user safe to retry, waiting for provider state, or already paid?

## Runtime Flip Criteria

Runtime reads may flip only when all criteria below are true for the target
environment:

- A release commit is reviewed and recorded.
- A database backup or restorable snapshot ID is captured.
- Migrations are applied through the order/attempt schema foundation.
- Dual-write remains enabled and verified for checkout creation, retries, and
  Stripe webhooks.
- Full order/attempt backfill dry-run reports zero issues and zero pending
  creates/updates, or a reviewed `--apply` has been run and followed by a clean
  dry-run.
- A read-parity audit compares legacy and order/attempt payment read models
  with zero stop-the-line mismatches.
- Staging has at least one accepted fresh Stripe test checkout proof on the
  same release or a newer reviewed release.
- Staging shadow mode has served legacy reads while computing order/attempt
  reads without mismatches for fresh checkout, paid webhook, retry/superseded
  behavior, and reconnect/latest-open behavior.
- TUI, API, app, storage, and admin tests pass with the new reader covered.
- `git diff --check`, `go test ./...`, and `go vet ./...` pass for the flip
  branch.
- Rollback to legacy reads is documented, tested in staging, and owned by the
  operator running the flip.
- Fulfillment remains explicitly out of the read flip, or a separate
  fulfillment migration has been reviewed and approved.
- Principal/product review accepts the staged report and approves the runtime
  read flip.

Until those criteria are met, keep the active payment read model on legacy
`payment_intents`.

## Staging Flip Slice

The first runtime flip slice is intentionally limited to Fly staging config:

```text
deploy/fly/staging/fly.toml
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
```

The deployment and rollback path is preserved in
`docs/payment-read-model-staging-flip-runbook-2026-05-31.md`. The prior
accepted staging shadow report is
`docs/payment-read-shadow-audit-staging-report-2026-05-31.md`, with zero
mismatches across `3` payment intents, `2` users, `3` payment views, and `2`
latest-open comparisons.

Legacy remains the rollback read model. This flip slice does not change `/pay`,
run backfill `--apply`, enable fulfillment, or broaden checkout/account web
behavior.
