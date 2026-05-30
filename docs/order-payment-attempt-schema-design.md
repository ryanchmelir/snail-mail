# Order And Payment Attempt Schema Design

This is the design note for replacing the current transitional retry model with an
explicit order/payment-attempt boundary. The schema foundation now exists in
`migrations/0015_mail_orders_payment_attempts.sql`. Checkout creation, retry,
and payment webhooks now dual-write `MailOrder` and `PaymentAttempt` records,
but terminal/API read models, checkout links, payment events, and fulfillment
still use the legacy `payment_intents` model until each read path is
deliberately flipped.

## Why Split The Model

The current checkout bridge deliberately treats each `payment_intents` row as a
local payment attempt. That made retry semantics possible without adding another
migration during the demo push, but it now overloads one table with two jobs:

- business/order identity for a rendered letter
- provider checkout attempt state for one Stripe Checkout Session

That overload leaks into read models. To explain retry history, the app groups
payment rows by `letter_id` and `rendered_artifact_id`, derives attempt numbers,
marks older unpaid rows as superseded, and makes paid rows win. This is a good
intermediate architecture, but public account history, receipts, support tools,
refunds, and fulfillment proof should not depend on inferred grouping forever.

## Design Principles

- One mail order owns the letter, rendered artifact, immutable price snapshot,
  and final payment outcome.
- One mail order can have many payment attempts.
- One payment attempt owns exactly one provider checkout session/payment object
  lifecycle.
- Checkout links authorize a redirect for a specific payment attempt, not for
  the whole account or letter contents.
- Stripe webhooks update payment attempts first, then roll up to the order and
  letter lifecycle.
- Fulfillment should key off a paid order, while still preserving which payment
  attempt proved payment.
- The TUI and `/pay/{token}` should keep consuming app read models; they should
  not learn the storage tables directly.
- Keep this bridge small. Account pages, receipt pages, and marketing surfaces
  can consume the model later without changing `/pay/{token}` into a website.

## Proposed Domain Objects

### `MailOrder`

`MailOrder` is the durable business object for one approved rendered letter at
one quoted price.

Recommended fields:

```text
id
user_id
letter_id
rendered_artifact_id
idempotency_key
status
currency
amount_cents
artifact_hash
page_count
receipt_email
return_name
return_address_lines
current_attempt_id
paid_attempt_id
created_at
updated_at
paid_at
cancelled_at
refunded_at
```

Recommended statuses:

```text
payment_required
payment_processing
paid
cancelled
refunded
```

Notes:

- Failed, canceled, and expired provider sessions usually belong to attempts,
  not the order. The order can stay `payment_required` while a retry is
  available.
- `payment_processing` means the active attempt is in provider processing and
  the order is not yet paid.
- `paid_attempt_id` should be set once and treated as the payment proof for
  fulfillment and receipts.
- If the rendered artifact or quoted price changes, create a new order rather
  than retrying the existing order.

### `PaymentAttempt`

`PaymentAttempt` is the durable provider-session attempt under an order.

Recommended fields:

```text
id
order_id
user_id
attempt_number
retry_of_attempt_id
superseded_by_attempt_id
idempotency_key
provider
provider_intent_id
provider_checkout_session_id
provider_payment_intent_id
checkout_url
status
currency
amount_cents
provider_status
failure_code
failure_message
expires_at
created_at
updated_at
processing_at
paid_at
failed_at
cancelled_at
expired_at
superseded_at
```

Recommended statuses:

```text
open
processing
paid
failed
canceled
expired
superseded
```

Notes:

- `status` is our local attempt state. `provider_status` can preserve raw or
  provider-shaped state when useful for support.
- `superseded` should be explicit once a newer attempt becomes current. That
  lets old links stop redirecting even if the provider session still has a URL.
- The attempt stores checkout URL and provider references because those are
  transport details of one provider session.
- Retry idempotency should be scoped to the failed/canceled/expired previous
  attempt. Retrying the same previous attempt should return the same retry
  attempt; retrying the retry attempt after it fails should create the next one.

## Relationship Changes

Current shape:

```text
letter
  -> rendered_artifact
  -> payment_intents
       -> checkout_links
       -> payment_events
       -> fulfillment_submissions
```

Target shape:

```text
letter
  -> rendered_artifact
  -> mail_order
       -> payment_attempts
            -> checkout_links
            -> payment_events
       -> fulfillment_submissions
```

The fulfillment submission should reference the `mail_order` as the business
proof and the paid `payment_attempt` as the provider payment proof. This avoids
tying fulfillment to a failed or superseded attempt while keeping auditability.

## Invariants To Preserve

- A user/idempotency key creates at most one order.
- An order has one immutable letter/artifact/price snapshot.
- An order has at most one paid attempt.
- An order has at most one active attempt in `open` or `processing`.
- A payment attempt belongs to exactly one order and user.
- Provider references remain unique per provider when present.
- A checkout link belongs to one payment attempt.
- An open checkout link may redirect only when its attempt is open and current
  for an unpaid order.
- A paid order prevents every non-paid attempt from exposing checkout URLs or
  retry actions.

Implemented foundation constraints and indexes:

```text
unique(user_id, idempotency_key) on mail_orders
unique(user_id, letter_id, rendered_artifact_id) on mail_orders
unique(order_id, attempt_number) on payment_attempts
unique(user_id, idempotency_key) on payment_attempts
unique(order_id) where payment_attempts.status = 'paid'
unique(order_id) where payment_attempts.status in ('open', 'processing')
unique(provider, provider_checkout_session_id) where provider_checkout_session_id <> ''
unique(provider, provider_payment_intent_id) where provider_payment_intent_id <> ''
```

Checkout link, payment event, and fulfillment foreign keys remain legacy during
the first dual-write phase. They should keep their existing `payment_intent_id`
columns during transition and add new attempt/order references only when the
corresponding read path is ready to consume them.

## Current Dual-Write Foundation

New checkout creation now writes a legacy `payment_intents` row and a matching
`MailOrder` plus `PaymentAttempt`. In the Stripe coordinator path, the attempt
exists before the hosted Checkout Session is created, then receives the provider
Session/PaymentIntent references and checkout URL after Stripe responds. Retry
creates the next attempt under the same order and marks the previous unpaid
attempt `superseded` with `superseded_by_attempt_id`.

Stripe webhook ingestion remains idempotent through the existing
`payment_events` provider-event key. After the legacy payment intent is updated,
the webhook path updates the matching payment attempt by provider reference and
rolls payment state up to the order. Browser return pages remain
non-authoritative; webhook/provider state is still the payment truth.

The TUI, `/pay/{token}` read behavior, payment history, checkout links,
payment events, and fulfillment queueing still read legacy payment-intent
records. This keeps the bridge behavior stable while new orders/attempts are
populated for the future read-model flip.

## Service Boundary Changes

`CheckoutCoordinator.StartCheckout`

- Create or reuse a `MailOrder` for the rendered artifact and price.
- Create the first `PaymentAttempt` under the order.
- Create a checkout link for that attempt before provider Session creation.
- Create the Stripe Checkout Session with token-specific return URLs.
- Fill provider references and checkout URL on the attempt.
- Mark the attempt as current on the order.

`CheckoutService.RetryPaymentIntentForUser`

- Keep the existing public method during transition for TUI compatibility.
- Internally resolve the supplied legacy payment intent or future attempt ID to
  an order/attempt.
- Require the current attempt to be failed, canceled, or expired.
- Supersede the previous unpaid attempt.
- Create the next attempt under the same order and return the same presentation
  model the TUI already understands.

`PaymentStatusService`

- Move from grouping `payment_intents` rows to loading `MailOrder` plus
  `PaymentAttempt` history.
- Preserve `PaymentStatusView`, `CheckoutAttemptView`, and
  `CheckoutAttemptHistory` so TUI and `/pay/{token}` do not churn.
- Keep a legacy fallback while old rows are being backfilled.

`CheckoutLinkService`

- Resolve token to `PaymentAttempt`, then to `MailOrder`.
- Redirect only if the attempt is open, current, unexpired, and the order is not
  paid.
- Render paid, processing, canceled, failed, expired, and superseded bridge
  pages from the same app read model.

`PaymentWebhookService`

- Resolve Stripe Checkout Session and PaymentIntent references to a
  `PaymentAttempt`.
- Update the attempt from the provider event.
- If the attempt becomes paid, atomically set the order `paid_attempt_id`,
  mark the order paid, mark the checkout link completed, and advance the letter
  to `payment_authorized`.
- If the attempt fails, cancels, or expires, keep the order retryable unless a
  paid attempt already exists.

`FulfillmentService`

- Queue fulfillment from a paid `MailOrder`.
- Store both `order_id` and `payment_attempt_id` on fulfillment submissions once
  the schema exists.
- Keep fulfillment retry/recovery independent from checkout retry semantics.

## Migration Strategy

The foundation migration has completed step 1, and new checkout/webhook writes
now perform step 7 for forward traffic. Historical backfill now has a safe
operator path:

```text
snailmail-admin payments order-attempts backfill --dry-run
snailmail-admin payments order-attempts backfill --apply
```

Dry-run is the default. The command reports scanned legacy rows, order/attempt
creates and updates, and blocking consistency issues before any write occurs.
Read paths should still stay on legacy payment intents until the downstream
foreign-key and read-model flips below are complete.

Use `docs/order-attempt-backfill-rollout.md` as the operator checklist before
running staging or production apply. The checklist defines report
interpretation, apply criteria, and stop-the-line mismatch codes.

1. Add `mail_orders` and `payment_attempts` alongside existing tables.
2. Backfill one order per existing `(user_id, letter_id, rendered_artifact_id)`
   group, preserving the existing artifact hash, page count, currency, and
   amount. This is implemented as an operator dry-run/apply command.
3. Backfill one payment attempt per existing `payment_intents` row, ordered by
   creation time inside each order. Older unpaid rows become explicit
   `superseded` attempts pointing at the paid attempt when present, otherwise
   the latest attempt.
4. Backfill `checkout_links.payment_attempt_id`, keeping
   `checkout_links.payment_intent_id` during transition.
5. Backfill `payment_events.payment_attempt_id` and later `mail_order_id`.
6. Backfill fulfillment submissions with `order_id` and paid
   `payment_attempt_id`.
7. Dual-write new checkout, retry, and webhook paths to the new tables while
   old read paths remain available.
8. Flip app reads to the order/attempt model with legacy fallback.
9. Remove or archive legacy `payment_intents` only after webhook, TUI, API, and
   fulfillment paths no longer require it.

## Resolved Decisions

- Use `MailOrder` and `PaymentAttempt` naming for now.
- Store both `status = superseded` and `superseded_by_attempt_id` so stale-link
  behavior is auditable.
- Browser success/cancel return pages are non-authoritative. Stripe webhooks
  and provider state remain authoritative.
- `MailOrder.status` stays payment/business-order oriented, not
  fulfillment-state oriented.
- Receipt email belongs on the order snapshot.
- Return address should become an account-level saved setting plus an immutable
  order/letter snapshot at send time.
- Refunds can begin as payment/order events later; no refund table is needed in
  the first schema slice.

## Remaining Questions

- Where should tax, postage, discount, and shipping breakdowns live once pricing
  moves beyond one total amount?
- How long should unpaid orders remain retryable after all attempts expire?
- Should later audit tables preserve old `payment_intents.id` values as
  explicit legacy references on `payment_attempts`, or is provider/idempotency
  lookup sufficient during the transition?
