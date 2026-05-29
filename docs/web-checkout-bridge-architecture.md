# Web Checkout Bridge Architecture

This document is the reference direction for turning hosted Stripe Checkout
from a raw provider URL into a first-party product surface. It is meant for the
TUI, web, and backend teams to share.

## Why This Exists

The TUI should not treat Stripe's Checkout URL as user-facing display content.
Provider URLs are long transport details. They wrap poorly, are fragile to copy
from boxed terminal layouts, and make the product feel like it is dumping
backend internals into the terminal.

The product should instead show a short first-party URL:

```text
https://stamps.sh/pay/f8M2qK9vR4pZ
```

That URL belongs to us, looks intentional, and redirects to Stripe only after
the server has verified that the token maps to an active checkout.

## Principal Decision

Build a first-party web checkout bridge inside `snailmail-api` before building
a broad web app.

This is not a separate product and not a new source of business truth. It is an
HTTP surface over the same application services the SSH TUI uses:

```text
SSH TUI  ----\
              app services ---- storage ---- Stripe/Lob adapters
Web/API ----/
```

The website can later grow into account history, receipts, saved addresses,
invites, and marketing pages. The first production-critical web feature is the
checkout bridge:

- `GET /pay/{token}` redirects to the provider checkout.
- `GET /pay/{token}/success` and `GET /pay/{token}/cancel` can become branded
  return pages.
- `POST /webhooks/stripe` remains the source of payment completion truth.

## External Constraints

- Stripe hosted Checkout uses a `success_url` and `cancel_url` for the return
  path. Embedded/custom Checkout modes have different return URL requirements.
  Keep our first slice on hosted Checkout.
- Stripe Checkout Sessions expose an `expires_at` timestamp and can be expired
  while open. Once expired, the customer can no longer complete that session.
- Stripe webhook signature verification requires the raw request body,
  `Stripe-Signature` header, and the correct endpoint secret. The webhook route
  must stay isolated from middleware that rewrites request bodies.

References:

- Stripe Checkout Session create API:
  https://docs.stripe.com/api/checkout/sessions/create
- Stripe Checkout Session retrieve/expire API:
  https://docs.stripe.com/api/checkout/sessions/retrieve
- Stripe webhook signature verification:
  https://docs.stripe.com/webhooks/signature

## Target Topology

Keep the modular monolith, with separate entrypoints when deployment needs
different network protocols:

```text
cmd/
  snailmail-sshd/      public SSH/TUI app
  snailmail-api/       HTTPS website, checkout bridge, webhooks
  snailmail-worker/    payment reconciliation and fulfillment jobs

internal/
  app/                 checkout, payment status, account, fulfillment services
  domain/              letters, users, payments, checkout links, lifecycle
  storage/             Postgres-backed interfaces and contract tests
  tui/                 terminal presentation only
  web/                 server-rendered pages, route handlers, templates
  payments/            Stripe adapter boundary, eventually split from app
```

Production DNS can still make this feel simple:

- `ssh stamps.sh` for the terminal experience on SSH.
- `https://stamps.sh/pay/{token}` for checkout handoff.
- `https://stamps.sh/account` later for optional web account surfaces.

SSH and HTTPS can share the same product domain because they use different
ports. They do not need to be the same process.

## Configuration

`SNAILMAIL_PUBLIC_BASE_URL` should become the canonical first-party HTTPS origin
for checkout URLs in production:

```text
SNAILMAIL_PUBLIC_BASE_URL=https://stamps.sh
```

Local development can keep using `http://127.0.0.1:23235`. If testing Stripe
return URLs from a hosted browser outside the local machine, use a tunnel or
deployed preview URL and update `SNAILMAIL_PUBLIC_BASE_URL` before creating the
Checkout Session.

`SNAILMAIL_CHECKOUT_LINK_SECRET` is required outside local development. The
runtime has a known development fallback only when the public base URL is local
and the environment is not production-like. Any deployed preview, staging, or
production environment should set a unique secret before creating checkout
links.

## Core Domain Addition

Add a `CheckoutLink` domain concept. It is a first-party access token for an
active hosted checkout, not a payment object itself.

Recommended fields:

```text
id
user_id
payment_intent_id
provider
provider_checkout_session_id
token_hash
status                  open | completed | expired | revoked
expires_at
created_at
updated_at
first_visited_at
last_visited_at
visit_count
```

Do not store the plaintext token. Generate the token once, return it to the TUI,
and store only a keyed hash such as HMAC-SHA256 with a server-side secret. The
current implementation stores a random nonce, derives the visible token from
that nonce with the server secret, and stores only the token hash for lookup.
Logs should never contain the full token.

Secret rotation needs a deliberate migration path. Because stored nonces are
resolved with the active secret and token hashes are keyed by that same secret,
rotating `SNAILMAIL_CHECKOUT_LINK_SECRET` invalidates outstanding links unless
the service supports a key ring. Before rotating in production, either let open
Checkout Sessions expire or add primary/secondary secret support that can
resolve old token hashes while minting new links with the primary secret.

Near-term, the link can point at the existing `payment_intents` table. Once
payment retry is built, introduce a clearer `payment_attempts` model:

- One letter/order can have many payment attempts.
- Each attempt owns exactly one provider Checkout Session.
- Each attempt can have one active checkout link.
- The letter/order tracks final payment state.

That future shape avoids overloading one `payment_intent` row when a user needs
to retry payment after expiration, cancellation, or failure.

## Token Policy

The example `abc123` is a UX sketch, not a security target.

Use random, URL-safe tokens with enough entropy to resist guessing. A practical
default is 16 base62 characters, which is still easy to copy and short enough
for 80-column terminals:

```text
https://stamps.sh/pay/f8M2qK9vR4pZx7Ab
```

Policy:

- Token generated with cryptographic randomness.
- Token stored as a keyed hash, not plaintext.
- Token expires no later than the Stripe Checkout Session.
- Missing, expired, completed, and revoked tokens must not reveal whether a
  letter exists.
- `/pay/{token}` must be rate-limited.
- The current process-local rate limiter is beta-only. Multi-instance
  production deployments need shared rate limiting such as Redis, Postgres, or
  edge/WAF controls keyed by IP and token prefix.
- The token authorizes redirect only. It must not reveal full names, addresses,
  letter contents, PDFs, or account details.

## Route Contract

### `GET /pay/{token}`

Primary user-facing short link.

Behavior:

1. Hash token and look up an active `CheckoutLink`.
2. If missing, expired, completed, or revoked, show a small first-party expired
   page or return `404`/`410` with no sensitive data.
3. If payment is already succeeded, show a paid/complete page instead of
   redirecting to Stripe.
4. If payment is still open, record a visit and redirect to the stored Stripe
   Checkout URL with `303 See Other`.
5. Add `Cache-Control: no-store` to all checkout bridge responses.

The redirect destination must always come from server-side provider state. Never
accept a redirect target from a query parameter.

### `GET /pay/{token}/success`

Optional branded return page after Stripe Checkout.

This page should not treat query parameters as payment truth. It can show a
"payment received, return to terminal" state if local webhooks already marked
the payment succeeded, or a "checking payment" state if webhook delivery is
still in flight.

Near term, Stripe Sessions can continue to use the generic
`/payments/stripe/success` and `/payments/stripe/cancel` return URLs because
the current flow creates the provider Session before the checkout token. Move to
token-specific `/pay/{token}/success` and `/pay/{token}/cancel` URLs when a
checkout coordinator can create the local payment attempt and token before
calling Stripe.

### `GET /pay/{token}/cancel`

Optional branded cancellation page.

It should tell the user the letter was not sent and that they can return to the
terminal. Later, this page can offer a retry action when retry semantics exist.

### `POST /webhooks/stripe`

Already exists and remains the authoritative payment completion path.

Rules:

- Preserve raw body for signature verification.
- Verify the Stripe signature before parsing business meaning.
- Record provider events idempotently.
- Acknowledge unsupported signed events as ignored.
- Update local payment state and letter lifecycle from supported events.

## TUI Contract

The TUI checkout surface should receive a presentation model, not build URL
logic locally.

Recommended read model:

```text
CheckoutPresentation
  payment_intent_id
  status
  amount
  short_checkout_url
  raw_provider_url
  expires_at
  can_refresh
  can_retry
```

Default TUI display:

```text
checkout ready

https://stamps.sh/pay/f8M2qK9vR4pZx7Ab

enter check payment   y copy link   r raw stripe link   esc back
```

Rules:

- Show the first-party short URL by default.
- Keep it on a plain line that fits within normal terminal widths.
- Do not wrap or decorate the URL in a way that becomes part of copy behavior.
- `y` may attempt OSC 52 clipboard copy.
- OSC 8 hyperlinks may make the URL clickable in supported terminals.
- Raw Stripe URL is an escape hatch only. If shown, render it on a plain
  unboxed line with no prefix on the same line.

Terminal-native niceties are progressive enhancement. The user must always be
able to manually copy the first-party URL.

## Checkout Creation Flow

Near-term flow that works with current code:

```text
TUI
  -> CheckoutService.CreatePaymentIntentForUser
    -> render/save letter artifact
    -> create Stripe Checkout Session
    -> persist payment intent with raw Stripe URL
    -> create/reuse CheckoutLink for that payment intent
  <- CheckoutPresentation with short URL
```

If short-link creation fails after Stripe session creation, the app can retry
link creation idempotently from the stored payment intent. Raw Stripe URL should
remain a fallback, not the normal presentation path.

Better future flow once retry and per-link return pages exist:

```text
TUI/Web
  -> CheckoutCoordinator.StartCheckout
    -> create payment attempt locally
    -> create CheckoutLink token
    -> create Stripe Checkout Session with first-party success/cancel URLs
    -> persist provider session references
  <- CheckoutPresentation
```

That future flow lets success/cancel URLs include the first-party token. It is
cleaner, but it requires more checkout orchestration than the current provider
boundary supports.

## Web App Growth Path

Do not jump straight to a heavy SPA to solve the URL problem.

Phase 1: Checkout bridge.

- Server-rendered Go pages in `snailmail-api`.
- Short pay redirect.
- Branded success/cancel pages.
- Existing Stripe webhook endpoint.
- No general web login required.

Phase 2: Account companion.

- Account history.
- Receipts.
- Saved addresses.
- Invite management.
- SSH key management and revocation.
- Magic-link or terminal-issued web session bootstrap.

Phase 3: Public website.

- Landing page.
- Pricing.
- FAQ.
- Docs/help.
- Invite request or waitlist.

The website should support the terminal product. It should not replace the
terminal as the flagship experience.

## API And Service Boundaries

Add an app-level service rather than putting this logic in the TUI or HTTP
handler:

```text
CheckoutLinkService
  CreateOrReuseForPaymentIntent(ctx, userID, paymentIntentID) -> CheckoutLink
  Resolve(ctx, token) -> CheckoutLinkResolution
  MarkVisited(ctx, linkID)
  ExpireForPaymentIntent(ctx, paymentIntentID)
```

`CheckoutService` or a new `CheckoutCoordinator` should assemble:

- render artifact
- payment intent/provider session
- checkout link
- TUI/web presentation model

Storage additions should get memory and Postgres implementations plus storage
contract tests, matching the rest of the codebase.

## Observability

Track these events without logging sensitive data:

- checkout link created
- checkout link visited
- checkout link expired
- checkout link redirected
- checkout link already paid
- checkout link lookup failed
- Stripe webhook received/ignored/processed/failed

Useful metrics:

- link create-to-visit latency
- link visit-to-payment latency
- checkout abandonment rate
- webhook delivery latency
- redirect failures
- payment success/failure/cancel counts

## Security And Abuse Notes

- HTTPS only in production.
- HSTS on the web domain.
- `Cache-Control: no-store` on checkout pages and redirects.
- No open redirects.
- Token hashes only.
- Unique checkout-link secrets outside local development.
- Redact tokens and provider URLs in logs.
- Rate-limit token lookup by IP and token prefix. The in-process limiter is
  acceptable for beta and local development only.
- Do not show PII on unauthenticated pay pages.
- Keep payment card data entirely inside Stripe-hosted Checkout.
- Treat webhooks as provider input, not user input, but still verify
  signatures and store idempotently.

## Implementation Slices

Slice A: documented route and domain shape.

- This document.
- Link from project context and product architecture docs.

Slice B: short checkout links.

- Add `CheckoutLink` domain/storage/migration.
- Create links after Stripe Checkout Session creation.
- Return `short_checkout_url` in the TUI payment read model.
- Add `GET /pay/{token}` redirect.
- Add focused route, storage, and app tests.

Slice C: terminal presentation.

- Replace default raw Stripe URL display with the first-party short URL.
- Add OSC 52 copy attempt behind `y`.
- Add OSC 8 hyperlink where practical.
- Preserve raw Stripe URL as a plain fallback screen.

Slice D: branded return pages.

- Replace generic success/cancel pages with first-party pages that can resolve
  local payment state.
- Consider per-token return URLs once checkout creation has a coordinator that
  can create the token before the provider Checkout Session.

Slice E: account companion.

- Terminal-issued web session bootstrap.
- Order history and receipt pages.
- Saved addresses and return address management.
- Invite administration.

## Non-Goals For The Short-Link Slice

- No terminal card entry.
- No full web account system.
- No marketing site redesign.
- No retry payment flow unless the payment attempt model is introduced.
- No PII display on unauthenticated web pages.
- No provider URL generation in the TUI.

## Open Questions

- Final domain: `stamps.sh`, another domain, or a subdomain like
  `pay.stamps.sh`.
- Token length tradeoff: 12 characters may be acceptable with rate limiting;
  16 is the recommended default.
- Whether success/cancel pages should be token-based immediately or remain
  session-based until the checkout coordinator exists.
- Whether retry semantics should arrive before Lob fulfillment or as part of
  the payment hardening slice.
- Whether the public website should be served by `snailmail-api` long term or
  split once marketing/account needs become materially different.
