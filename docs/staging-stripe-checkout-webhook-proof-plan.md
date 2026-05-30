# Staging Stripe Checkout And Webhook Proof Plan

Date: 2026-05-30
Status: staging SSH/TUI entrypoint configured; public IPv4 path verified;
Stripe test-mode webhook endpoint configured

This plan defines the next Web Checkout staging milestone:

```text
Stripe test checkout works against Fly staging and webhooks update payment state reliably.
```

This plan does not approve `--apply`, payment read-model flips, `/pay` runtime
changes, fulfillment enablement, live Lob sends, account pages, receipt pages,
or marketing surfaces.

## Current Staging Answer

Current Fly staging can now expose the SSH/TUI checkout creation path over the
public hostname. Platform allocated the owner-approved dedicated Fly IPv4 for
raw SSH/TCP and verified that `snailmail-staging.fly.dev:23234` reaches Wish.
Platform also configured the Stripe test-mode webhook endpoint for
`https://snailmail-staging.fly.dev/webhooks/stripe` and updated Fly's
`STRIPE_WEBHOOK_SECRET` from that endpoint's signing secret.

The deployed staging app has:

- public HTTPS API for `/healthz`, `/pay/{token}`, return pages, and webhooks;
- packaged binaries for `snailmail-api`, `snailmail-admin`, `snailmail-sshd`,
  and `snailmail-worker`;
- active Fly process groups: `api` and `sshd`; and
- public TCP service on port `23234` for SSH/TUI.

The `sshd` process and private Fly proxy path have reached the Wish SSH stack.
The public hostname now resolves to the dedicated Fly IPv4 and reaches the
Go/Wish SSH server before expected auth rejection. See
`docs/staging-ssh-dedicated-ipv4-proof-2026-05-30.md`.

The Stripe webhook endpoint is enabled in test mode with the checkout/payment
events listed below. See
`docs/staging-stripe-webhook-endpoint-config-2026-05-30.md`.

Before the platform SSH/TUI slice, the deployed staging app did not have:

- an active SSH/TUI process group;
- a TCP service for the terminal app;
- an admin command that creates a rendered letter plus Stripe checkout; or
- an HTTP route that creates checkout sessions.

The platform SSH/TUI slice adds the `sshd` process group and TCP service. The
remaining owner input for an operator proof is a known
`SNAILMAIL_INVITE_CODES` Fly secret value. Do not print the invite code in
docs, logs, or chat.

The create-checkout path currently lives in the SSH/TUI entrypoint. The root
`main.go` wires durable storage, Stripe payment provider selection,
`CheckoutLinkService`, `CheckoutCoordinator`, and `CheckoutService` into the
TUI. The TUI calls `CheckoutService.CreatePaymentIntentForUser` after the
operator completes review. The HTTP API only receives and displays payment
state; it does not create letters, rendered artifacts, or Stripe Checkout
Sessions.

## SSH/TUI Entrypoint

Platform enabled a staging SSH/TUI entrypoint for the packaged
`/app/snailmail-sshd` binary so the proof can exercise the same app-layer
checkout creation path as the TUI.

Configured path:

- add an `sshd` Fly process group that runs `/app/snailmail-sshd`;
- expose a TCP service for port `23234`;
- keep API as the sole migration owner;
- set `SNAILMAIL_RUN_MIGRATIONS=false` for `sshd`;
- keep `SNAILMAIL_PAYMENT_PROVIDER=stripe`;
- keep `SNAILMAIL_PUBLIC_BASE_URL=https://snailmail-staging.fly.dev`;
- keep fulfillment disabled and live sends false;
- require invite/operator gating for staging SSH access; and
- decide the staging host-key persistence posture before exposing the TCP
  service.

Staging host-key persistence posture: use one always-on `sshd` Machine with
Fly `persist_rootfs = "always"` for the `sshd` process group. The Wish host key
is generated at `/app/.ssh/snailmail_ed25519` and persists across restarts and
deploy updates for this proof. Move to an explicit Fly Volume or
secret-managed host key before scaling SSH beyond one Machine.

The process group in `docs/fly-staging-provisioning.md` is active:

```toml
[env]
  SNAILMAIL_HOST = "0.0.0.0"
  SNAILMAIL_PORT = "23234"
  SNAILMAIL_REQUIRE_INVITE = "true"

[processes]
  sshd = "sh -lc 'SNAILMAIL_RUN_MIGRATIONS=false exec /app/snailmail-sshd'"

[[services]]
  processes = ["sshd"]
  internal_port = 23234
  protocol = "tcp"
  auto_stop_machines = "off"
  auto_start_machines = true
  min_machines_running = 1

  [[services.ports]]
    port = 23234
```

Required staging secrets or owner inputs for the SSH proof:

```text
SNAILMAIL_DATABASE_URL
SNAILMAIL_CHECKOUT_LINK_SECRET
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
SNAILMAIL_INVITE_CODES
```

`STRIPE_SECRET_KEY` must be test mode. Do not use a live Stripe key for this
proof.

Current owner input needed before the operator can connect:

```text
Use the current owner-known staging invite code, or set SNAILMAIL_INVITE_CODES
as a Fly secret to a fresh owner-known invite code if rotation is needed.
```

## Proof Preconditions

Before creating a checkout:

1. Confirm the reviewed release commit and Fly release ID.

2. Capture or reference a current staging backup/snapshot ID.

3. Confirm app status includes:

   ```text
   api  started  1/1 checks passing
   sshd started
   ```

4. Confirm API health:

   ```bash
   curl -fsS https://snailmail-staging.fly.dev/healthz
   ```

5. Confirm the public SSH path is not relying on Fly shared IPv4 for raw
   SSH/TCP:

   ```bash
   flyctl ips list -a snailmail-staging
   ```

   Expected before the public SSH proof from an IPv4 operator network:

   ```text
   v4 public ingress (dedicated)
   ```

6. Confirm Stripe webhook endpoint configuration:

   ```text
   https://snailmail-staging.fly.dev/webhooks/stripe
   ```

   Required event coverage should match the README webhook list:

   ```text
   checkout.session.completed
   checkout.session.async_payment_succeeded
   checkout.session.async_payment_failed
   checkout.session.expired
   payment_intent.succeeded
   payment_intent.payment_failed
   payment_intent.canceled
   payment_intent.processing
   ```

7. Confirm the `STRIPE_WEBHOOK_SECRET` Fly secret corresponds to that staging
   Stripe webhook endpoint.

8. Confirm no worker loop or live send setting is enabled:

   ```text
   SNAILMAIL_FULFILLMENT_ENABLED=false
   SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
   SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
   ```

Do not print database URLs, provider secrets, checkout tokens, full provider
URLs, customer addresses, or letter bodies in the proof report.

## Checkout Generation Steps

After Platform enables the SSH/TUI entrypoint:

1. Connect to staging SSH with the owner-provided invite/access code:

   ```bash
   ssh -p 23234 invite-<code>@snailmail-staging.fly.dev
   ```

2. In the TUI, configure a test return address through Account or the sender
   profile flow. Use non-sensitive synthetic test data.

3. Save, validate, and approve the return address. Staging currently uses the
   fake address-validation provider, so a normal-looking address should be
   deliverable.

4. Compose a short synthetic letter to a synthetic recipient.

5. Validate and approve the recipient address.

6. Advance through preview and review to create the payment.

7. Record only the redacted first-party short-link shape:

   ```text
   https://snailmail-staging.fly.dev/pay/<redacted-token>
   ```

8. Do not record the raw Stripe Checkout URL.

Expected result:

- TUI shows the first-party short checkout link.
- The link is on the staging public base URL.
- A legacy `payment_intents` row exists.
- Matching `mail_orders` and `payment_attempts` rows exist through dual-write.
- The Stripe Checkout Session uses token-specific return URLs under
  `/pay/{token}/success` and `/pay/{token}/cancel`.

## Browser Payment Steps

1. Open the first-party short checkout link.

2. Confirm `/pay/{token}` redirects to Stripe hosted Checkout.

3. Complete Stripe Checkout with a Stripe test card, for example:

   ```text
   4242 4242 4242 4242
   future expiry
   any CVC
   any postal code
   ```

4. Confirm Stripe returns to:

   ```text
   https://snailmail-staging.fly.dev/pay/<redacted-token>/success
   ```

5. Confirm the first-party return page reaches a paid or checking-payment state
   without exposing addresses, letter contents, raw provider URLs, or account
   data.

## Webhook Proof Steps

1. In Stripe test-mode logs, confirm the staging webhook endpoint received the
   expected checkout/payment events and returned `2xx`.

2. In Fly logs, confirm `POST /webhooks/stripe` did not report signature,
   unsupported-event, or storage errors for the checkout events.

3. Return to the TUI and press `r` to refresh payment state.

4. Expected TUI state:

   ```text
   paid
   ```

5. Reopen the first-party short checkout link after webhook completion.

6. Expected `/pay/{token}` behavior after payment:

   - no redirect to Stripe;
   - first-party paid/complete page; and
   - `Cache-Control: no-store`.

7. Run the order/attempt dry-run again as a read-only consistency check:

   ```bash
   flyctl ssh console -a snailmail-staging --process-group api \
     --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run"'
   ```

   If this is the first staging checkout, expected shape is:

   ```text
   payment_intents_scanned: 1
   groups_scanned: 1
   orders_existing: 1
   orders_to_create: 0
   orders_created: 0
   orders_to_update: 0
   orders_updated: 0
   attempts_existing: 1
   attempts_to_create: 0
   attempts_created: 0
   attempts_to_update: 0
   attempts_updated: 0
   issues: 0
   ```

   Different counts are acceptable if staging already has additional checkout
   rows, but `issues` must remain `0`, and no `*_created` or `*_updated`
   counters should appear in dry-run mode.

## Stop Conditions

Stop the proof and preserve a blocker report if any of these happen:

- `sshd` process group or TCP service is not available.
- The operator cannot connect through SSH with invite gating.
- Stripe key mode is not test mode.
- The webhook endpoint secret cannot be tied to
  `https://snailmail-staging.fly.dev/webhooks/stripe`.
- The TUI cannot create a checkout without adding a new product surface.
- The short link is missing or not on `https://snailmail-staging.fly.dev`.
- `/pay/{token}` does not redirect to Stripe while the attempt is open.
- Stripe webhook delivery is not `2xx`.
- TUI refresh does not converge to paid after webhook delivery.
- `/pay/{token}` still redirects to Stripe after the payment is paid.
- The read-only order/attempt dry-run reports any issue.
- Any command would require exposing secrets, database URLs, raw provider URLs,
  full addresses, or letter content.

## Report Template

Preserve the proof report in `docs/` with:

```text
Report date:
Fly app:
Fly org slug:
Reviewed release commit:
Fly release ID:
Backup/snapshot source:
Backup/snapshot ID:
SSH/TUI process group release:
Stripe endpoint:
Checkout token: redacted
Limited/non-mutating commands run:
TUI checkout result:
Stripe redirect result:
Webhook delivery result:
TUI refresh result:
/pay post-payment result:
Order/attempt dry-run consistency counts:
Issues/warnings:
Apply run: no
Read-model flip: no
Secrets exposed: no
```

## Coordination Request For Platform

Platform should provide either:

- an approved Fly deploy that enables the `sshd` process group and TCP service
  for `snailmail-staging`; or
- an owner-approved, in-environment command that creates a Stripe checkout
  through the same app-layer path as the TUI without adding a broad web/API
  checkout creation surface.

The first option is preferred because the next milestone is explicitly about
the terminal-to-web Stripe checkout bridge.
