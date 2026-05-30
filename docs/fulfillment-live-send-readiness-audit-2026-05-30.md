# Fulfillment Live-Send Readiness Audit: Recipient Canonicalization

Date: 2026-05-30
Baseline: `main` at `41801ad`
Scope: fulfillment review of the recipient canonicalization boundary after the
Address A5 implementation landed. This audit updates readiness posture only; it
does not approve or enable live sends.

Current note: this audit is historical to `41801ad`. Return-address/account
validation UX landed afterward; use
`docs/fulfillment-live-send-readiness-checklist.md` for the current live-send
gate state.

## Conclusion

Recipient validation and correction canonicalization is now satisfied for the
live-send readiness checklist.

Approved normalized recipient addresses now become the canonical
preview/render/payment/fulfillment input, and fulfillment rechecks the exact
stored recipient validation ID before provider submission. This closes the
recipient-side risk that a user-approved correction could diverge from the
rendered artifact or the mailed address.

Live sends remain blocked.

## Satisfied By Current Main

- `internal/app.ApprovedCanonicalAddress` derives the canonical mailed
  recipient from an approved deliverable or needs-correction validation
  snapshot, using provider-normalized fields when present and entered fields as
  fallback.
- `AddressValidationReview` exposes canonical approved name/address fields, and
  the TUI approval path applies those values to the draft before payment
  review.
- Checkout requires the current render input to match the approved canonical
  recipient address before creating payment, then persists the recipient
  validation ID on letters and mail orders.
- Fulfillment treats the letter recipient as canonical. It verifies the stored
  recipient validation ID belongs to the same user and purpose, is approved and
  deliverable or needs-correction, and matches the canonical letter recipient
  address.
- Fulfillment rechecks rendered artifact metadata against the canonical letter
  before provider submission. It does not substitute provider-normalized text at
  submit time.
- Missing, stale, unapproved, undeliverable, or provider-unavailable recipient
  snapshots fail closed before payment or fulfillment.
- Recipient provider calls remain on explicit validation actions; preview,
  autosave, reconnect, checkout, and fulfillment reuse stored snapshots.

## Still Blocked

- `SNAILMAIL_FULFILLMENT_LIVE_SENDS` remains disabled and must not be relaxed.
- A first-class return-address/account validation UX is still missing.
  Fulfillment can require validation of the configured return address at submit
  time, but there is no durable account return-address model carrying an
  approved return validation ID.
- Return-address correction approval and canonicalization still need the same
  explicit approval posture as recipient corrections.
- Principal/product approval for real physical mail has not been granted.
- The exact live-release commit still needs final preflight: Lob test-mode
  verification, address-validation smoke checks, fake-provider one-shot worker
  run, and admin list/detail/inspect-provider verification in the target
  environment.
- Alert delivery remains structured logs unless routed delivery is added or an
  explicit operational exception is approved.

## Operator Posture

No live-send pilot should be scheduled from this baseline. The recipient gate is
no longer the blocker; the remaining hard blockers are return-address/account
validation UX, operational alert posture, exact-commit preflight, and explicit
principal/product approval.
