# Production Checkout Readiness - 2026-06-01

Status: staging checkout readiness passed on Fly release v26 for the corrected
launch-simple target. This is staging evidence only; do not use it as
production cutover approval until the private production test-mode smoke is
explicitly run and accepted.

## Launch-Simple Checkout Contract

Hosted Stripe Checkout should be intentionally small for launch:

- first-party `/pay/<redacted-token>` is the product surface;
- Stripe Checkout is the transport surface;
- Stripe is test mode until a private production smoke is explicitly approved;
- Checkout is card-focused for launch, with Apple Pay acceptable when Stripe
  presents it as a card-backed wallet;
- no crowded ecommerce, financing, or account-transfer method list should be
  visible;
- customer-facing line-item copy should be simple. Release v26 still shows
  `stamps.sh letter` plus plain page-count copy; product preference is to move
  the item name to `Letter` unless principal/product says the current label is
  final.
- no customer-facing USPS, rendering, Lob, provider, or internal pipeline copy
  should appear in hosted Checkout.

The local app-level guardrail is
`internal/app/stripe_checkout_test.go::TestStripeCheckoutProviderCreatesHostedSession`:
it asserts `payment_method_types[0]=card`,
`wallet_options[link][display]=never`, no
`automatic_payment_methods[enabled]`, no second payment method type,
`stamps.sh letter`, and no internal USPS/rendering/Lob terms in the hosted
product copy.

## `/pay` Read Model Contract

The payment bridge stays small and first-party. It may redirect, or render
bridge return/state pages, but it must not expand into account, receipt, or
marketing surfaces.

The route layer reads checkout state through `PaymentStatusService` with the
configured runtime read model. The new API coverage explicitly runs
`/pay/<token>`, `/pay/<token>/success`, and `/pay/<token>/cancel` with
`PaymentReadModelOrderAttempt` for:

- open redirect;
- open success/cancel returns;
- paid return and post-paid reopen;
- canceled return/reopen;
- expired return/reopen;
- superseded original link and retry link.

## Production Stripe Mode Decision

Production Stripe cutover should be two-step:

1. Private production test-mode smoke.
   Use production hostnames and production deployment shape, but test-mode
   Stripe keys and a matching signed test-mode webhook endpoint. Create one
   synthetic checkout through SSH/TUI, complete Stripe test payment, verify
   webhook convergence, no-store return pages, post-paid `/pay` non-redirect,
   zero parity mismatches, and no fulfillment/live-send mutation.
2. Live-mode cutover only when approved.
   Switch live-mode Stripe secrets and webhook endpoint only after principal /
   product approval, the private production test-mode smoke is accepted, and
   support/rollback checks are ready.

This slice does not change production config.

## Fulfillment Duplicate Posture

Checkout retry/reopen flows must not create duplicate fulfillment submissions.
The current app boundary queues fulfillment from `MailOrder.PaidAttemptID`, not
from whichever payment attempt is latest or reopened. Fulfillment submission
idempotency uses user, letter, artifact, and the paid payment intent, and storage
still enforces one active submission per letter.

Coverage:

- `TestFulfillmentServiceQueuesPaidOrderForConfiguredProvider` proves repeated
  queue calls return the existing submission.
- `TestFulfillmentServiceQueuePaidOrderIgnoresNonPaidRetryAttempts` proves an
  extra non-paid retry/reopen attempt on the same paid order does not change the
  fulfillment payment intent and does not create a second submission.

No fulfillment worker behavior changed in this slice.

## Staging Evidence

Fresh staging proof records:

- `docs/staging-checkout-production-readiness-proof-2026-06-01.md`
  records the earlier release v24 stop-the-line proof.
- `docs/staging-checkout-production-readiness-proof-v25-2026-06-01.md`
  records the release v25 rerun.
- `docs/staging-checkout-production-readiness-proof-v26-2026-06-01.md`
  records the release v26 success rerun, including screenshot evidence.

Result:

- SSH/TUI created a fresh first-party `/pay/<redacted-token>` link.
- `/pay/<redacted-token>` redirected to Stripe hosted Checkout.
- Stripe branding showed `stamps.sh`.
- Hosted Checkout showed `stamps.sh letter` and plain `1 page letter` copy.
- No internal USPS/rendering/Lob/provider-pipeline copy was observed.
- Link, Klarna, Bank, Amazon Pay, Cash App Pay, PayPal, Affirm, Afterpay, and
  US bank account options were absent.
- Apple Pay remained visible and is accepted as a card-backed wallet under the
  corrected launch target.
- Stripe test payment completed.
- TUI refresh converged to paid state after signed webhook delivery.
- `/pay/<redacted-token>/success` and post-paid `/pay/<redacted-token>`
  returned `200` with `Cache-Control: no-store`; post-paid `/pay` did not
  redirect back to Stripe.
- Limited and full read parity both reported zero mismatches across 13 payment
  intents and 4 users.

Resolved v25 blockers:

- `wallet_options[link][display]=never` removed the bulky Link save-info flow
  and Link-powered alternate funding methods.
- The expired-session parity normalization removed the legacy canceled versus
  order/attempt expired mismatch.

Stripe documents `wallet_options.link.display=never` for Checkout Sessions and
Dashboard payment-method controls for individual payment methods such as Apple
Pay. If owner/operator later wants Apple Pay hidden too, treat that as a Stripe
Dashboard payment-method configuration decision, not a readiness failure under
the corrected target.

## Cutover Criteria

Runtime reads and production checkout mode may move forward only when all are
true:

- current main is deployed to staging and confirmed by release evidence;
- fresh staging SSH/TUI checkout shows card-focused hosted Checkout with
  simple letter copy and no noisy financing/account-transfer method list;
- no internal USPS/rendering/provider copy appears in hosted Checkout;
- Stripe test payment completes;
- signed webhook converges payment, order, and attempt state to paid;
- `/pay/<redacted-token>/success` is the dark stamps.sh return page with
  `Cache-Control: no-store`;
- reopening `/pay/<redacted-token>` after paid state does not redirect to
  Stripe;
- parity remains zero mismatch;
- fulfillment remains disabled unless Fulfillment explicitly owns that slice;
- support has a rollback path for Stripe mode and payment read model settings.
