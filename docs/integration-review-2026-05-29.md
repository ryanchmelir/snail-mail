# Integration Review: Checkout Bridge And Fulfillment Foundation

Date: 2026-05-29

This review covers the first combined delivery from the Web Checkout Bridge
Engineer and Fulfillment Platform Engineer. Both workstreams landed in the same
working branch, so this document records the integrated baseline, review notes,
and branch-separation rules for future work.

## Executive Verdict

Accept as a development milestone.

Both workstreams followed the intended architecture:

- Business truth lives in `domain`, `app`, and `storage`, not the TUI.
- New durable state has memory and Postgres implementations.
- New migrations exist and pass the Postgres storage contract suite.
- Provider integrations are behind app-level boundaries.
- Fake providers exist before relying on real providers.
- Webhook endpoints preserve raw bodies and verify signatures before state
  changes.
- TUI changes consume read models rather than provider internals.

The combined work is not production-complete. It is ready to become the next
baseline after the follow-up fixes below are folded in and tracked.

Follow-up update: the first Web Checkout and Fulfillment review fixes have now
been folded into this integration baseline. Web Checkout added the production
secret guard; Fulfillment added `submission_unknown`, ambiguous-error handling,
Lob submit-config validation, and the forward migration that keeps unknown
submissions active for uniqueness.

## Verification Performed

Passed:

```bash
go test ./...
SNAILMAIL_TEST_DATABASE_URL='postgres://snailmail:snailmail@localhost:54329/snailmail?sslmode=disable' go test ./internal/storage/postgres -run TestStoreContract -count=1 -v
go test ./internal/app -run 'TestFulfillment|TestCheckoutLink|TestLob' -count=1 -v
SNAILMAIL_DATABASE_URL='postgres://snailmail:snailmail@localhost:54329/snailmail?sslmode=disable' SNAILMAIL_STORAGE=postgres go run ./cmd/snailmail-worker
git diff --check
```

The worker correctly booted with Postgres and exited without submitting mail
because fulfillment is disabled by default.

An API boot probe reached Postgres successfully but could not bind
`127.0.0.1:23235` because an existing local `snailmail` process was already
listening on that port.

## Web Checkout Bridge Review

Owner: Web Checkout Bridge Engineer

Delivered:

- `CheckoutLink` domain/storage/migration.
- HMAC-derived short checkout links.
- `/pay/{token}`, `/pay/{token}/success`, and `/pay/{token}/cancel`.
- `Cache-Control: no-store` on checkout bridge responses.
- Provider URL redirect from stored server-side state only.
- Payment read-model support for `short_checkout_url`.
- TUI default display of first-party short links.

What went well:

- The route shape matches the architecture direction.
- Raw Stripe URLs are now treated as fallback/transport detail.
- Storage parity landed across memory and Postgres.
- Token lookup, expiry, visits, and completed-payment handling are tested.
- API route tests cover redirect and return-page behavior.

Critiques and follow-ups:

- Stripe Checkout Session creation still uses generic
  `/payments/stripe/success` and `/payments/stripe/cancel` return URLs. The
  token-specific return pages exist, but they cannot be used until checkout
  orchestration creates the token before creating the provider session.
- Rate limiting is process-local. This is fine for local/dev and single-process
  beta, but production multi-instance deployment will need shared rate limiting
  or edge/WAF coverage.
- Token reconstruction from nonce is a conscious compromise: the plaintext token
  is not stored, but token regeneration remains possible with the server secret.
  Keep this documented; rotating the secret invalidates existing short links.

Recommended next assignment:

- Decide whether token-specific success/cancel URLs move into the next checkout
  coordinator slice or remain a later refinement.

## Fulfillment Platform Review

Owner: Fulfillment Platform Engineer

Delivered:

- Durable fulfillment submissions/events.
- `migrations/0009_fulfillment.sql`.
- Memory and Postgres storage implementations.
- Store contract coverage.
- Fake fulfillment provider.
- `FulfillmentService` queue/submit/provider-event flow.
- Guarded Lob adapter.
- Lob webhook signature verification and `POST /webhooks/lob`.
- `cmd/snailmail-worker`.
- Runtime provider selection and live-send guard.

What went well:

- The fake provider path exercises the same app service boundary as Lob.
- The worker defaults to doing nothing unless fulfillment is explicitly enabled.
- Live Lob keys are blocked unless `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`.
- Submission idempotency is modeled around letter/artifact/payment.
- Provider webhook handling mirrors the Stripe discipline: signed unsupported
  events are ignored; invalid signatures fail.
- The rendered artifact is used as the fulfillment boundary.

Critiques and follow-ups:

- The worker is a one-pass poller. That is acceptable for this slice, but the
  next operational slice should define retry/backoff, leases/locking, and
  concurrency semantics before multiple workers run.
- `submission_unknown` now prevents unsafe terminal failure on ambiguous submit
  outcomes, but its operational recovery policy is still open: automatic retry,
  manual review, or provider reconciliation before retry.
- Address parsing is intentionally narrow. This should be replaced by explicit
  address validation/correction before production fulfillment.

Recommended next assignment:

- Add worker retry/lease semantics before any always-on worker deployment.
- Decide and document the recovery policy for `submission_unknown`.

## Workstream Separation Policy

Yes, future work should happen on separate branches.

The two streams touched overlapping files:

- `internal/storage/store.go`
- `internal/storage/memory/store.go`
- `internal/storage/postgres/store.go`
- `internal/storage/storetest/storetest.go`
- `internal/api/server.go`
- `internal/api/server_test.go`
- `internal/runtime/env.go`
- `README.md`
- `CHANGELOG.md`
- `docs/project-context.md`

That overlap is manageable when reviewed intentionally, but it is not a good
default collaboration model.

Future branch plan:

- Web Checkout Bridge Engineer works from `codex/web-checkout-bridge-*`.
- Fulfillment Platform Engineer works from `codex/fulfillment-platform-*`.
- TUI/UX Engineer works from `codex/tui-ux-*`.
- Principal/integration work happens on `codex/integration-*`.

Branch rules:

- One workstream per branch.
- One vertical slice per PR.
- Shared storage/interface changes should land before UI consumption when
  possible.
- If two branches need the same boundary file, the principal/integrator decides
  order and resolves the shared interface deliberately.
- Each PR must include docs/changelog updates, focused tests, and a short
  handoff note.
- Do not let a UI branch invent backend truth to unblock itself. Add or request
  an app read model instead.

Recommended order from this baseline:

1. Principal/integrator accepts this combined baseline.
2. Web Checkout Bridge Engineer opens a follow-up worktree/branch for token
   return-page orchestration decisions.
3. Fulfillment Platform Engineer opens a follow-up worktree/branch for worker
   operations and `submission_unknown` recovery policy.
4. TUI/UX Engineer opens a follow-up worktree/branch to polish short-link display,
   optional copy/hyperlink behavior, and fulfillment status surfaces.

## Baseline Status

This work should be treated as an integrated development baseline. It should
not be split retroactively into two branches; the better path is to land it
together and separate the next workstreams cleanly in Git worktrees.
