# Staging Stripe Checkout Preview Link Proof - 1db209d - 2026-06-02

This report preserves the redacted staging acceptance proof for the Stripe
Checkout `Letter Preview` link flow on current `main` commit `1db209d`.

No raw checkout tokens, raw Stripe Checkout URLs, provider object IDs, invite
codes, full addresses, letter body, database URLs, or PDF bytes are recorded.
The PDF preview was verified by headers, hash, and byte count; no PDF screenshot
is stored because it can expose customer content.

## Target

- App: `snailmail-staging`
- Fly release: `v37`
- Fly release ID: `Nj7oGMlVVpZ7JTo2Q8A8PpVK`
- Fly image tag: `deployment-01KT5FYDVP84ASHKJTMEE1G4A8`
- Source commit under proof: `1db209d`
- Proof path: public SSH/TUI to first-party `/pay/<redacted-token>` to
  Stripe-hosted Checkout test mode
- Guardrails: no deploy, no payment method changes, no read-model changes, no
  fulfillment changes, no worker loop, no live sends, no migrations, no apply
  path, no production config change, no `/pay` runtime change

## Fresh Checkout

Command path:

```text
ssh -tt -i <operator-key> -p 23234 staging@snailmail-staging.fly.dev
```

The proof created a fresh synthetic letter through the SSH/TUI path. The body
was intentionally long enough to produce a multi-page rendered artifact.

Observed TUI states:

- Review screen showed lightweight order facts: sender/recipient summary, page
  count, price, customer-visible mail reference, and hosted-payment note.
- Rendered artifact page count shown in TUI: `3`
- TUI payment screen showed the first-party payment link.
- TUI payment screen did not show `Exact PDF preview:`.
- TUI payment screen did not show `top gap = mailing window`.
- TUI payment screen did not show a second visible exact-preview link.

## Preview Route And Artifact Match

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
```

Downloaded preview metadata:

```text
byte_count: 7821
sha256: sha256:87c361bc2eea8f81fee7fb8e1da1eeb3c8e380955b5f60faeee655afdada43ad
```

Persisted artifact metadata from the order detail operator path:

```text
rendered_artifact_page_count: 3
rendered_artifact_byte_count: 7821
rendered_artifact_hash: sha256:87c361bc2eea8f81fee7fb8e1da1eeb3c8e380955b5f60faeee655afdada43ad
```

Result:

```text
preview_byte_count_matches_persisted_artifact: true
preview_hash_matches_persisted_artifact: true
persisted_artifact_page_count_at_least_2: true
```

## Stripe Checkout

Browser automation opened `/pay/<redacted-token>` before payment and observed:

```text
GET /pay/<redacted-token>: 303
cache_control: no-store
location_is_stripe_checkout: true
```

Stripe-hosted Checkout observations:

```text
reached_stripe_checkout: true
stripe_copy_has_letter_preview: true
stripe_copy_has_open_preview: true
stripe_copy_uses_exact_pdf_wording: false
preview_link_count: 1
preview_link_href_is_first_party_preview: true
preview_link_target: _blank
preview_link_rel: noopener
```

Clicking `open preview` from Stripe Checkout created a new browser tab. The
original Stripe Checkout tab remained on Checkout and payable after returning
from the preview tab.

Payment result:

```text
stripe_test_payment_completed: true
returned_to_first_party_success_route: true
```

## Webhook And TUI Convergence

Post-payment support lookup:

```text
mail_order_status: paid
payment_state: paid
payment_intent_status: succeeded
latest_attempt_status: paid
checkout_session_state: paid
checkout_link_status: completed
attempt_count: 1
page_count: 3
support_issue_count: 0
```

The SSH/TUI payment screen refreshed to:

```text
Payment received.
Mail: paid, not queued yet
Payment: paid
```

## Return Pages

Success route:

```text
GET /pay/<redacted-token>/success: 200
cache_control: no-store
content_type: text/html; charset=utf-8
location_present: false
first_party_dark_page_signal: true
stripe_redirect_signal: false
```

Reopen route after paid state:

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

## Address Validation And Fulfillment Handoff

The fresh paid order has both validation approvals:

```text
recipient_validation_approved: true
return_validation_approved: true
fulfillment_submission_status: missing
```

Approved 2+ page `mail_order_id` for Fulfillment preflight:

```text
order_85e4abf882c932de7f262497413411d5
```

Fulfillment was not enabled and no fulfillment submission was created.

## Payment Read Parity

Limited parity run:

```text
payment_read_shadow_audit: true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 20
users_scanned: 4
payment_views_compared: 20
latest_open_compared: 4
mismatches: 0
```

Full parity run:

```text
payment_read_shadow_audit: true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 20
users_scanned: 4
payment_views_compared: 20
latest_open_compared: 4
mismatches: 0
```

Both parity runs were read-only and did not change
`SNAILMAIL_PAYMENT_READ_MODEL`, create checkout links, expire checkout links,
run apply paths, or print checkout URLs.

## Result

Accepted for staging proof:

- Fresh SSH/TUI checkout created a 3-page rendered artifact.
- TUI Review stayed lightweight.
- TUI payment screen showed only the first-party payment link.
- Stripe Checkout showed `Letter Preview: open preview`.
- The preview link opened in a new tab.
- The preview route returned exact persisted PDF bytes with privacy headers.
- The original Stripe Checkout tab remained payable after preview.
- Stripe test payment completed.
- Signed webhook convergence updated payment/order/attempt state to paid.
- `/pay/<redacted-token>/success` and post-paid `/pay/<redacted-token>` stayed
  first-party, no-store, and did not redirect to Stripe.
- Limited and full parity both reported `mismatches: 0`.
