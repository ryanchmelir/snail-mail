# Order And Payment Attempt Schema Design

This is a design note for replacing the current beta retry model with an
explicit order/payment-attempt boundary. It is not a migration plan to apply
yet; no schema files should be added until the model is reviewed and aligned.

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

Potential index constraints once migrations are approved:

```text
unique(user_id, idempotency_key) on mail_orders
unique(order_id, attempt_number) on payment_attempts
unique(user_id, idempotency_key) on payment_attempts
unique(order_id) where payment_attempts.status = 'paid'
unique(order_id) where payment_attempts.status in ('open', 'processing')
unique(provider, provider_checkout_session_id) where provider_checkout_session_id <> ''
unique(provider, provider_payment_intent_id) where provider_payment_intent_id <> ''
unique(payment_attempt_id) on checkout_links
unique(token_hash) on checkout_links
```

These are sketches, not migration text.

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

## Migration Strategy To Align Later

Do not implement this until the model is accepted.

1. Add `mail_orders` and `payment_attempts` alongside existing tables.
2. Backfill one order per existing `(user_id, letter_id, rendered_artifact_id)`
   group, preserving the existing artifact hash, page count, currency, and
   amount.
3. Backfill one payment attempt per existing `payment_intents` row, ordered by
   creation time inside each order.
4. Backfill `checkout_links.payment_attempt_id`, keeping
   `checkout_links.payment_intent_id` during transition.
5. Backfill `payment_events.payment_attempt_id` and later `mail_order_id`.
6. Backfill fulfillment submissions with `order_id` and paid
   `payment_attempt_id`.
7. Dual-write new checkout and retry paths to the new tables while old
   read paths remain available.
8. Flip app reads to the order/attempt model with legacy fallback.
9. Remove or archive legacy `payment_intents` only after webhook, TUI, API, and
   fulfillment paths no longer require it.

## Open Questions For Alignment

- Table/domain name: `mail_orders`/`MailOrder` or a more product-specific
  alternative?
- Should `superseded` be a stored attempt status, a nullable
  `superseded_by_attempt_id`, or both? This design recommends both because it
  makes stale-link behavior auditable.
- Should canceled user returns mark an attempt canceled immediately, or only
  Stripe webhook/session expiration should do that? The current bridge still
  treats return pages as non-authoritative.
- Should `MailOrder.status` include fulfillment states, or should fulfillment
  remain entirely in letter/submission read models? This design keeps payment
  and fulfillment separate.
- Where should receipt email, return address, and tax/shipping breakdown live
  once those surfaces become real?
- How long should unpaid orders remain retryable after all attempts expire?
- Do we need an explicit refund attempt/event model before public scale, or can
  refunds begin as order/payment events?
