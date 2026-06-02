# First-Party PDF Preview Surface

Status: implemented for the checkout bridge.

The product decision in `docs/lob-letter-rendering-contract.md` makes the
generated PDF artifact the launch preview source of truth. The preview surface
therefore serves the persisted rendered artifact bytes tied to the checkout
payment intent, not a terminal approximation and not a provider preview.

## Route

```text
GET /pay/{token}/preview
```

The route reuses the existing short checkout token from `/pay/{token}`. That
token is already generated from a server-side nonce and checkout-link secret,
stored only as a hash, and expires with the checkout link. No second preview
token table is introduced in this slice.

Access is allowed only while the checkout link is still within its expiry
window and resolves to an open or paid checkout. Expired, revoked, superseded,
or unknown links return a branded unavailable page instead of artifact bytes.

## Artifact Boundary

The app loads the payment intent from the checkout link and then loads the
rendered artifact referenced by that payment intent. Before serving the PDF it
checks that:

- artifact ID matches the payment intent artifact ID;
- user and letter IDs match;
- artifact hash matches the payment snapshot when present;
- page count matches the payment snapshot when present;
- artifact format is `application/pdf`;
- content bytes are present.

The response body is the exact persisted PDF bytes. Previewing the PDF does not
mark the checkout link visited and does not redirect to Stripe.

## Headers

Preview and checkout bridge routes set:

```text
Cache-Control: no-store
X-Robots-Tag: noindex, nofollow, noarchive
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
```

Successful previews also set:

```text
Content-Type: application/pdf
Content-Disposition: inline; filename="stamps-letter-preview.pdf"
```

## Checkout Surface

The TUI keeps a lightweight Review screen with order facts before payment:
sender/recipient summary, page count, price, and customer-visible mail
reference. It does not provide the exact PDF preview affordance.

When the TUI has a first-party short checkout link, the payment screen shows
only the payment link:

```text
Payment link:
https://stamps.sh/pay/{token}
```

When Stripe Checkout is created from that first-party link, the hosted submit
area includes the exact preview link:

```text
Preview the exact PDF before paying: open preview
```

Raw Stripe Checkout URLs remain fallback transport detail only, and the TUI
does not duplicate the preview link on the payment screen.

## Privacy

The implementation adds no logs and no support/admin output containing letter
body, preview text, full addresses, checkout URLs, provider URLs, invite codes,
raw Stripe IDs, raw Lob IDs, card/bank data, database URLs, or secrets.

Shared docs should discuss route shape, headers, state, and redacted IDs only.
Do not paste PDF content, letter text, full addresses, or checkout tokens into
support notes or rollout evidence.

## Scope

This slice only adds Stripe Checkout custom text for the first-party preview
link and removes the duplicate TUI preview link. It does not change Stripe
payment methods, Stripe webhook handling, payment read-model settings,
fulfillment behavior, migrations, or `/pay/{token}` redirect behavior.
