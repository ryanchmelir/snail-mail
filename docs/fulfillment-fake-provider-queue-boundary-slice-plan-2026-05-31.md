# Fulfillment Fake-Provider Queue Boundary Slice Plan

Date: 2026-05-31
Status: plan only; no queue command implemented yet.

This slice plans the narrow app/admin boundary needed after staging discovery
proved paid orders exist but no fulfillment submissions exist to inspect or
submit. The goal is to let an operator create exactly one pending fake-provider
fulfillment submission from exactly one paid, validated staging order, then
continue the existing fake-provider paid-letter preflight.

This does not approve Lob live sends, does not submit live Lob mail, does not
start the worker loop, and does not run a broad fulfillment queue scan.

## Current Blocker

The staging rerun in
`docs/fulfillment-fake-provider-paid-letter-preflight-discovery-rerun-2026-05-31.md`
stopped correctly because:

```text
no fulfillment submissions matched
```

Payment order/attempt rows were consistent, but there was no pending fake
fulfillment submission for `snailmail-admin payments orders detail` or the
one-shot fake-provider worker to inspect.

## Non-Goals And Guardrails

- Fake provider only.
- One explicit `mail_order_id` supplied by an operator.
- No Lob API calls.
- No live Lob sends.
- No `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`.
- No worker loop.
- No broad queue claim, order scan, or `--latest` shortcut.
- No addresses, names, letter body, preview lines, checkout URLs, raw Stripe
  provider ids, raw Lob provider ids, or provider secrets in command output.
- No TUI behavior in this slice.

## Proposed App Boundary

Add an order-targeted app method beside the existing letter-targeted queue
method:

```go
FulfillmentService.QueuePaidOrderForFakeProvider(
    ctx context.Context,
    request FulfillmentQueuePaidOrderRequest,
) (FulfillmentQueuePaidOrderResult, error)
```

The request should require:

```text
order_id
dry_run
confirm_fake_provider
confirm_queue_one
```

The app method should be the only mutating path used by the admin command. It
may share lower-level validation helpers with `QueuePaidLetter`, but the admin
command should not create `domain.FulfillmentSubmission` rows directly.

The method must load and verify one exact order graph:

- `MailOrder` by the supplied `order_id`;
- `Letter` from the order;
- `RenderedArtifact` from the order;
- the order's `PaidAttemptID`;
- the matching legacy `PaymentIntent` through the paid attempt's provider
  references while fulfillment still records `PaymentIntentID`;
- recipient validation metadata from the order and letter; and
- the account return-address validation metadata needed before a fake worker
  submit can be considered safe.

Do not call the provider from this method. The provider is used only as the
configured queue target name, and it must be `fake`.

## Readiness Checks

The app boundary should refuse to queue when any of these checks fail:

- order id is missing;
- provider is missing or not `fake`;
- live sends are enabled;
- worker loop is enabled in the admin environment;
- order status is not `paid`;
- `PaidAttemptID` is missing;
- paid attempt is missing or does not belong to the order;
- paid attempt status is not `paid`;
- paid attempt is superseded, failed, canceled, expired, or not the order's
  selected paid attempt;
- matching legacy payment intent is missing;
- matching legacy payment intent is not paid;
- payment intent user, letter, artifact, hash, page count, amount, or currency
  does not match the order/artifact;
- artifact is missing or does not match the order and letter;
- letter is not `payment_authorized` or already `queued` for the same exact
  order/artifact/payment boundary;
- recipient validation is missing, not approved, stale/mismatched, or blocks
  mail;
- return-address validation is missing, not approved, stale/mismatched, or
  blocks mail;
- an active fulfillment submission already exists for the letter and does not
  exactly match this order/artifact/payment boundary; or
- any active submission exists in `pending`, `submission_unknown`, or
  `retry_exhausted` for the same letter with a different idempotency key.

`failed` and `cancelled` historical submissions should stay visible to
operators, but they must not let the command silently pick a new target without
explicit product/engineering review. The first implementation should fail
closed if any prior submission makes uniqueness ambiguous.

## Mutation Semantics

Dry-run should be the default. In dry-run mode, the command returns the same
readiness report and exits without creating a submission or advancing the
letter.

Apply mode should require both confirmations:

```text
--confirm-fake-provider
--confirm-queue-one
```

When applied, the method should:

- compute the same idempotency key as the fulfillment service would use for
  this exact user, letter, artifact, and payment intent;
- create exactly one `pending` `FulfillmentSubmission` with provider `fake`;
- leave `provider_submission_id` empty;
- leave `attempt_count` at `0`;
- leave `next_attempt_at`, `lease_owner`, and `lease_expires_at` empty;
- advance the letter to `queued` only after the submission exists; and
- return the created or exact idempotent existing submission.

Idempotency is allowed only for the exact same order/artifact/payment boundary.
If the existing submission belongs to a different artifact, payment intent, or
provider, the command must fail instead of treating the run as safe.

## Proposed Admin Command

Add a fulfillment-admin command, not a TUI action:

```bash
snailmail-admin fulfillment queue paid-order \
  --order-id "$MAIL_ORDER_ID" \
  --dry-run
```

Apply form:

```bash
snailmail-admin fulfillment queue paid-order \
  --order-id "$MAIL_ORDER_ID" \
  --confirm-fake-provider \
  --confirm-queue-one
```

The command should require the operator to run with these safe env values:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_PROVIDER=fake or missing/default fake
```

It should reject `SNAILMAIL_FULFILLMENT_PROVIDER=lob` even when live sends are
disabled, because this queue-boundary slice is explicitly fake-provider only.

## Output Contract

Print a redacted, line-oriented report that operators can paste into run notes:

```text
fulfillment_queue_paid_order=true
mode: dry-run|apply
mail_order_id: order_...
letter_id: letter_...
mail_order_status: paid
payment_attempt_id: attempt_...
payment_attempt_status: paid
payment_provider: stripe
payment_intent_id: payment_...
payment_intent_status: succeeded
rendered_artifact_id: artifact_...
rendered_artifact_hash: sha256:...
rendered_artifact_page_count: 1
recipient_validation_id_present: true
recipient_validation_approved: true
return_validation_id_present: true
return_validation_approved: true
existing_fulfillment_submission_id: -
created_fulfillment_submission_id: fulfill_...
fulfillment_submission_status: pending
fulfillment_submission_provider: fake
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
ready_for_fake_paid_preflight: true
queue_issue_count: 0
operator_note: safe to continue with read-only detail and one-shot fake-provider preflight only
```

Do not print recipient names, return names, street/city/state/postal lines,
letter body, rendered preview text, checkout URLs, Stripe raw provider ids,
Lob provider ids, webhook tokens, API keys, or database URLs.

After a successful apply, operators should run the already-existing read-only
detail path:

```bash
snailmail-admin payments orders detail --submission-id "$FULFILLMENT_SUBMISSION_ID"
```

The fake one-shot worker remains prohibited unless that detail command reports:

```text
ready_for_fake_paid_preflight: true
preflight_issue_count: 0
```

## Test Plan For Implementation

Add focused tests for both app/service and admin command behavior:

- dry-run returns a safe report and creates no fulfillment submission;
- apply requires `--confirm-fake-provider` and `--confirm-queue-one`;
- apply creates exactly one pending fake submission for one explicit paid,
  validated order;
- repeated apply returns the exact idempotent submission only when the
  order/artifact/payment boundary matches;
- provider `lob` is rejected, even with live sends disabled;
- live sends enabled is rejected;
- worker loop enabled is rejected;
- unpaid, canceled, refunded, or structurally inconsistent orders are rejected;
- missing/superseded/non-paid payment attempts are rejected;
- missing or mismatched legacy payment intents are rejected;
- missing, unapproved, stale, mismatched, or blocking recipient validation is
  rejected;
- missing, unapproved, stale, mismatched, or blocking return validation is
  rejected;
- existing active fulfillment submissions for the letter are not duplicated;
- command output omits addresses, names, letter body, checkout URLs, raw
  provider ids, and provider secrets; and
- the created row is immediately visible through
  `snailmail-admin payments orders detail --submission-id ...` as ready for the
  fake-provider paid-letter preflight.

## Staging Runbook After Implementation

After this boundary is implemented and deployed to staging:

1. Re-run the guardrail checks from
   `docs/fulfillment-fake-provider-paid-letter-preflight-plan-2026-05-30.md`.
2. Select exactly one paid staging `mail_order_id` from operator-approved
   evidence; do not use a broad scan shortcut.
3. Run the new queue command in dry-run mode.
4. Stop unless `ready_for_fake_paid_preflight: true` and `queue_issue_count: 0`.
5. Run the apply command once with both confirmations.
6. Run `fulfillment submissions list` and stop unless exactly one due pending
   fake row exists.
7. Run `payments orders detail --submission-id ...` and stop unless it reports
   no preflight issues.
8. Continue to the existing one-shot fake-provider worker command only if all
   existing preflight stop conditions remain satisfied.

## Remaining Live-Send Blockers

This queue-boundary slice only unblocks the fake-provider paid-letter staging
preflight. Lob live sends remain blocked on exact-release preflight execution,
production Lob account/webhook/secret review, central log retention posture,
and explicit principal/product approval.
