# Staging Checkout PDF Preview Proof v34 - 2026-06-02

Status: passed with a fresh staging SSH/TUI letter.

This report preserves the v34 staging proof for the first-party checkout PDF
preview and Stripe test checkout flow. It intentionally omits raw checkout
tokens, Stripe Checkout URLs, provider object IDs, addresses, letter text,
invite codes, secrets, database URLs, and PDF bytes.

## Target

- App: `snailmail-staging`
- Hostname: `snailmail-staging.fly.dev`
- Fly release version: `v34`
- Fly release ID: `rel_oek82g5ng899y6qv`
- Process groups observed: `api` and `sshd`
- Payment provider: Stripe test mode
- Payment read model: `order_attempt`
- Fulfillment enabled: `false`
- Fulfillment live sends: `false`

## Fresh SSH/TUI Checkout

Command path:

```sh
ssh -tt -i <operator-key> -p 23234 staging@snailmail-staging.fly.dev
```

Observed TUI flow:

```text
Fresh synthetic letter created through SSH/TUI: yes
First-party /pay/<redacted-token> link shown: yes
First-party /pay/<redacted-token>/preview link shown: yes
TUI post-payment refresh state: paid
TUI post-payment fulfillment state: paid, not queued yet
```

The TUI displayed only first-party payment and preview links. The raw Stripe
Checkout URL stayed hidden behind the backup-link fallback.

## Preview Route Evidence

Successful preview request:

```text
GET /pay/<redacted-token>/preview: HTTP 200
Content-Type: application/pdf
Cache-Control: no-store
X-Robots-Tag: noindex, nofollow, noarchive
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
Location header present: false
```

Artifact match:

```text
Downloaded preview SHA-256 matched persisted rendered_artifact_hash: true
Downloaded preview byte count matched persisted rendered_artifact_byte_count: true
Persisted artifact format: application/pdf
Artifact matched order/payment boundary: true
```

The artifact hash and byte count were used only for comparison and are not
preserved here.

Unavailable preview control:

```text
GET /pay/not-a-real-token/preview: HTTP 410
Content-Type: text/html; charset=utf-8
Cache-Control: no-store
X-Robots-Tag: noindex, nofollow, noarchive
Page title: PDF Preview Unavailable - stamps.sh
PDF magic bytes present: false
```

## Checkout Redirect Evidence

Before payment, the first-party pay route still handed off to Stripe:

```text
GET /pay/<redacted-token>: HTTP 303
Stripe Checkout Location present: true
Cache-Control: no-store
X-Robots-Tag: noindex, nofollow, noarchive
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
```

The raw Stripe redirect URL is not preserved.

## Hosted Stripe Checkout Evidence

Observed hosted Checkout signals:

```text
Stripe Checkout host: checkout.stripe.com
Checkout title: stamps.sh
Customer-visible item copy: stamps.sh letter
Visible card fields: yes
Visible submit button: yes
```

Observed payment-method surface:

```text
Card: present
Link: absent
Klarna: absent
Bank / US bank account: absent
Amazon Pay: absent
Cash App Pay: absent
PayPal: absent
Affirm: absent
Afterpay: absent
Apple Pay: absent in the headless browser run
```

Interpretation: the v34 hosted Checkout surface is launch-simple for this
proof run: card-focused, stamps.sh branded, and free of noisy ecommerce,
financing, or account-transfer methods. Apple Pay did not appear in the
headless automation environment; if Stripe presents Apple Pay in a real browser,
that remains acceptable as a card-backed wallet under the current product
decision.

Stripe test Checkout was completed with Stripe's generic successful test-card
path through the hosted browser flow.

## Paid Return Evidence

After Stripe test payment, the order/payment state converged to paid:

```text
mail_order_status: paid
payment_attempt_status: paid
payment_intent_status: succeeded
checkout_session_state: paid
checkout_link_status: completed
provider checkout/payment intent references present: true
```

The `/pay/<token>/success` route is read-only for payment state, so the paid
status observed by admin lookup, order detail, and TUI refresh is provider
state convergence rather than a browser-return side effect.

First-party success page:

```text
GET /pay/<redacted-token>/success: HTTP 200
Cache-Control: no-store
Content-Type: text/html; charset=utf-8
X-Robots-Tag: noindex, nofollow, noarchive
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
Location header present: false
Page title: Payment Received - stamps.sh
Paid body signal: true
Dark stamps.sh style signal: true
```

Reopening the pay link after payment:

```text
GET /pay/<redacted-token>: HTTP 200
Cache-Control: no-store
Content-Type: text/html; charset=utf-8
X-Robots-Tag: noindex, nofollow, noarchive
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
Location header present: false
Page title: Payment Received - stamps.sh
Paid body signal: true
Dark stamps.sh style signal: true
```

## Payment Parity

Limited parity audit:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 16
users_scanned: 4
payment_views_compared: 16
latest_open_compared: 4
mismatches: 0
```

Full parity audit:

```text
payment_read_shadow_audit=true
mode: read-only
legacy_read_model: legacy
shadow_read_model: order_attempt
payment_intents_scanned: 16
users_scanned: 4
payment_views_compared: 16
latest_open_compared: 4
mismatches: 0
```

Both parity runs were read-only. They did not change
`SNAILMAIL_PAYMENT_READ_MODEL`, create checkout links, expire checkout links,
run an apply path, or print checkout URLs.

## Fulfillment Handoff

The fresh paid order has both validation approvals:

```text
recipient_validation_approved: true
recipient_validation_provider: lob
recipient provider mode: test
return_validation_approved: true
ready_to_queue_lob_test_submission: true
fulfillment_submission_status: missing
```

Approved `mail_order_id` for Fulfillment Lob test-mode paid-order preflight:

```text
order_5d35ae2da83cacefe5ddbf02ba920612
```

No fulfillment submission was created in this Web Checkout proof.

## Guardrails Held

- No production config change.
- No `/pay` runtime behavior change.
- No payment read-model setting change.
- No fulfillment enablement.
- No live sends.
- No worker loop enablement.
- No migrations.
- No apply path.
- No raw checkout tokens, customer addresses, letter body, provider object IDs,
  provider URLs, invite codes, secrets, database URLs, or PDF bytes preserved.

## Notes

The admin support/detail surfaces do not expose `checkout_links.visit_count`.
The implementation and route tests cover that `/pay/{token}/preview` does not
mark the link visited. In this staging proof, the preview request itself
returned `HTTP 200` with no redirect, and the unpaid `/pay/{token}` route still
returned the expected first-party `303` handoff to Stripe afterward.
