# Staging Auto-Fulfillment Proof - a6de8b9 - 2026-06-03

Status: passed for the normal app-boundary payment-to-fulfillment queue proof.
The fresh paid order created one queued Lob fulfillment submission without an
operator queue command. Provider submission was not claimed in this proof; the
row remained pending while the staging worker leased/retried it.

This report intentionally omits raw checkout tokens, raw Stripe Checkout URLs,
provider object IDs, provider URLs, invite codes, full addresses, letter body,
database URLs, secrets, screenshots that could expose letter content, and PDF
bytes. The preview PDF was verified by headers, hash, and byte count only.

## Target

```text
Fly app: snailmail-staging
Fly release version: v40
Fly release ID: JLxbo4k22JZxnTqlbRMPDD0n
Fly image tag: deployment-01KT5MW5Y6K2FEPCKPPHY7N71A
Fly release created_at: 2026-06-03T02:28:21Z
Source commit under proof: a6de8b9
Mail order under proof: order_3de10b989442acfe796f532a85649daf
```

Command path:

```text
ssh -tt -i <operator-key> -p 23234 staging@snailmail-staging.fly.dev
```

Read-only admin evidence paths:

```text
snailmail-admin payments orders support-lookup --mail-ref <redacted-mail-ref>
snailmail-admin payments orders detail --order-id order_3de10b989442acfe796f532a85649daf
snailmail-admin fulfillment submissions detail --submission-id <app-fulfillment-submission-id>
snailmail-admin fulfillment submissions list --status pending,submitted,submission_unknown,retry_exhausted,failed --limit 200
snailmail-admin payments order-attempts parity --limit 25
snailmail-admin payments order-attempts parity
```

No `fulfillment queue`, `submit-lob-test`, migration, apply, production config,
payment read-model flip, `/pay` behavior change, live-send enablement, or manual
worker command was run by this proof.

## Fresh SSH/TUI Checkout

The proof created a fresh synthetic letter through the staging SSH/TUI path.
The letter body was synthetic and not recorded. The rendered artifact was a
multi-page PDF.

Observed TUI review/payment states:

```text
Review screen showed lightweight order facts: true
Rendered page count: 3
Price: $3.97
TUI payment screen showed first-party /pay/<redacted-token> link: true
TUI payment screen showed "Exact PDF preview:": false
TUI payment screen showed "top gap = mailing window": false
```

Pre-payment support lookup showed a single candidate for the customer-visible
mail reference and no fulfillment submission yet:

```text
result: found
candidate_count: 1
mail_order_id: order_3de10b989442acfe796f532a85649daf
letter_state: payment_required
mail_order_status: payment_required
payment_state: open
latest_attempt_status: open
checkout_session_state: open
checkout_link_status: open
page_count: 3
rendered_artifact_byte_count: 7461
rendered_artifact_hash_present: true
recipient_validation_approved: true
return_validation_approved: true
fulfillment_submission_status: missing
fulfillment_attempt_count: 0
support_next_action_ask_customer_to_complete_payment: true
```

## Letter Preview

Preview request:

```text
GET /pay/<redacted-token>/preview
```

Observed response:

```text
status: 200
content_type: application/pdf
cache_control: no-store
x_robots_tag: noindex, nofollow, noarchive
referrer_policy: no-referrer
x_content_type_options: nosniff
location_present: false
byte_count: 7461
sha256: sha256:8a46d548aeaa302d9deba60fce29ebc04e351d6385c36e628833b6ca60ff8026
```

Persisted artifact metadata from the order detail path:

```text
rendered_artifact_hash: sha256:8a46d548aeaa302d9deba60fce29ebc04e351d6385c36e628833b6ca60ff8026
rendered_artifact_page_count: 3
rendered_artifact_byte_count: 7461
```

Result:

```text
preview_byte_count_matches_persisted_artifact: true
preview_hash_matches_persisted_artifact: true
persisted_artifact_page_count_at_least_2: true
```

Stripe-hosted Checkout showed the preview affordance:

```text
stripe_copy_has_letter_preview: true
stripe_copy_has_open_preview: true
stripe_copy_uses_exact_pdf_wording: false
preview_link_count: 1
preview_link_href_is_first_party_preview: true
preview_link_target: _blank
preview_link_rel: noopener
preview_opened_new_tab: true
original_stripe_checkout_tab_remained_payable_after_preview: true
```

The Chromium PDF viewer did not expose the preview URL in the popup address bar
in automation, but the clicked anchor was the first-party preview URL and a new
tab opened with `_blank` / `noopener`. The preview route itself was verified
separately with the headers and artifact match above.

## Payment And Return Pages

Before payment, the first-party pay route handed off to Stripe:

```text
GET /pay/<redacted-token>: 303
cache_control: no-store
location_is_stripe_checkout: true
```

Stripe test payment completed and returned to the first-party success route:

```text
stripe_test_payment_completed: true
returned_to_first_party_success_route: true
success_route_is_first_party: true
```

Success route after payment:

```text
GET /pay/<redacted-token>/success: 200
cache_control: no-store
content_type: text/html; charset=utf-8
location_present: false
first_party_dark_page_signal: true
stripe_redirect_signal: false
```

Reopening the pay link after paid state:

```text
GET /pay/<redacted-token>: 200
cache_control: no-store
content_type: text/html; charset=utf-8
location_present: false
first_party_dark_page_signal: true
stripe_redirect_signal: false
```

Result: reopening the first-party payment link after paid state did not redirect
back to Stripe.

## Webhook, TUI, And Fulfillment Convergence

Post-payment support lookup showed payment/webhook convergence and one queued
fulfillment submission:

```text
result: found
candidate_count: 1
mail_order_id: order_3de10b989442acfe796f532a85649daf
letter_state: queued
mail_order_status: paid
mail_order_paid_at: 2026-06-03T02:36:33Z
payment_state: paid
payment_intent_status: succeeded
paid_at: 2026-06-03T02:36:33Z
latest_attempt_status: paid
checkout_session_state: paid
checkout_link_status: completed
page_count: 3
rendered_artifact_byte_count: 7461
rendered_artifact_hash_present: true
recipient_validation_approved: true
return_validation_approved: true
fulfillment_submission_id: fulfill_fd603c229b583da1dacb3c38648056ab
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 2
fulfillment_submitted_at: -
fulfillment_accepted_at: -
fulfillment_mailed_at: -
```

TUI refresh after paid state showed:

```text
Payment received.
Mail: queued for mailing
Payment: paid
```

Order detail for the same order showed the same fulfillment submission and
matching artifact:

```text
mail_order_id: order_3de10b989442acfe796f532a85649daf
letter_state: queued
mail_order_status: paid
mail_order_paid_at: 2026-06-03T02:36:33Z
payment_attempt_status: paid
payment_intent_status: succeeded
rendered_artifact_hash: sha256:8a46d548aeaa302d9deba60fce29ebc04e351d6385c36e628833b6ca60ff8026
rendered_artifact_page_count: 3
rendered_artifact_byte_count: 7461
fulfillment_submission_id: fulfill_fd603c229b583da1dacb3c38648056ab
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 1
recipient_validation_approved: true
return_validation_approved: true
```

The worker leased the queued row during the proof window:

```text
fulfillment_submission_status: pending
provider: lob
provider_submission_id_present: false
attempt_count_observed: 1..3
lease_owner: staging-lob-worker
```

Interpretation: the normal payment/webhook path created the fulfillment queue
request automatically. It did not require an operator queue command. The proof
does not claim Lob provider submission, because no provider submission ID was
present and the row remained pending while leased/retried by the staging worker.

## Duplicate Submission Check

The app schema has a unique active fulfillment-submission index by letter, and
the support/order detail paths returned one fulfillment submission for this
order. A read-only list across pending/submitted/unknown/failed-style statuses
showed exactly one matching row for the fresh letter:

```text
matching_rows_for_fresh_letter: 1
fulfillment_submission_id: fulfill_fd603c229b583da1dacb3c38648056ab
letter_id: letter_b8f3bba62faf257413464d3e470d7905
status: pending
provider: lob
provider_submission_id_present: false
attempts: 3
```

A narrower raw SQL aggregate count through Fly MPG was attempted for extra
confirmation, but `flyctl mpg connect` opened the proxy and the psql connection
closed before the query ran. No database URL or secret was printed. The
acceptance evidence above therefore relies on the app's support/detail/list
read surfaces and the unique active-letter storage invariant.

## Payment Read Parity

Limited parity run:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 21
users_scanned: 4
payment_views_compared: 21
latest_open_compared: 4
mismatches: 0
```

Full parity run:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 21
users_scanned: 4
payment_views_compared: 21
latest_open_compared: 4
mismatches: 0
```

Both parity runs were read-only and did not change
`SNAILMAIL_PAYMENT_READ_MODEL`, create checkout links, expire checkout links,
run apply paths, or print checkout URLs.

## Result

Accepted for this staging proof:

- Fresh SSH/TUI checkout created a 3-page rendered artifact.
- TUI payment showed the first-party payment link and did not show the old exact
  preview or mailing-window helper copy.
- Stripe Checkout showed `Letter Preview: open preview`.
- The preview link opened in a new browser tab and the original Checkout tab
  remained payable.
- The preview route returned the exact persisted PDF bytes with no-store and
  privacy headers.
- Stripe test payment completed.
- Signed webhook convergence updated order/payment/attempt state to paid.
- `/pay/<redacted-token>/success` and post-paid `/pay/<redacted-token>` stayed
  first-party, no-store, and did not redirect to Stripe.
- The normal app boundary auto-created one queued/pending Lob fulfillment
  submission for the paid order.
- No manual queue command, submit command, apply path, live-send enablement, or
  payment read-model flip was used.
- The TUI and support/order detail surfaces exposed the queued fulfillment
  state safely.
- Limited and full parity both reported `mismatches: 0`.

Fresh `mail_order_id` for the proof:

```text
order_3de10b989442acfe796f532a85649daf
```
