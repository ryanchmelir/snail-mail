# Stripe Checkout Preview Link Proof Plan - 2026-06-02

Status: ready for the next staging deployment. Do not treat this plan as
staging evidence until the implementation commit has actually been deployed.

This proof verifies the intended customer flow after the preview link moves
from the TUI payment screen into Stripe Checkout custom text.

## Guardrails

- Stripe test mode only.
- No production config change.
- No `/pay` runtime behavior change.
- No payment read-model setting change.
- No fulfillment enablement.
- No live sends.
- No worker loop enablement.
- No migrations.
- No apply path.
- Do not record raw checkout tokens, raw Stripe Checkout URLs, provider object
  IDs, full addresses, letter body, invite codes, secrets, database URLs, or
  PDF bytes.

## Required Flow

1. Open the staging SSH/TUI path and create a fresh synthetic letter with a
   body long enough to produce a 2+ page PDF.
2. Verify the TUI Review screen gives lightweight order facts only:
   sender/recipient summary, page count, price, and mail reference.
3. Create the hosted payment from the TUI.
4. Verify the TUI payment screen still shows the first-party
   `/pay/<redacted-token>` payment link.
5. Verify the TUI payment screen does not show:
   `Exact PDF preview:`
6. Verify the TUI payment screen does not show:
   `top gap = mailing window`
7. Open the first-party payment link and follow the redirect to Stripe
   Checkout.
8. Verify Stripe Checkout shows:
   `Letter Preview: open preview`
9. Click the `open preview` link in Stripe Checkout.
10. Verify the preview opens in a new browser tab with `target="_blank"` /
    `rel="noopener"` behavior.
11. Verify the new tab serves `/pay/<redacted-token>/preview` as
    `200 application/pdf` with:
    `Cache-Control: no-store`,
    `X-Robots-Tag: noindex, nofollow, noarchive`,
    `Referrer-Policy: no-referrer`, and
    `X-Content-Type-Options: nosniff`.
12. Verify the preview PDF hash and byte count match the persisted rendered
    artifact for the payment intent.
13. Return to the original Stripe Checkout tab.
14. Complete payment with a Stripe test card.
15. Verify the TUI converges to paid after refresh.
16. Verify `/pay/<redacted-token>/success` is first-party, no-store, and does
    not redirect to Stripe.
17. Verify reopening `/pay/<redacted-token>` after payment is first-party,
    no-store, and does not redirect to Stripe.
18. Run limited and full parity audits and require `mismatches: 0`.

## Evidence To Preserve

- Deployed Fly release version and release ID.
- Source commit under test.
- Redacted TUI Review screenshot or transcript showing order facts.
- Redacted TUI payment screenshot or transcript showing the first-party payment
  link and absence of the TUI preview link.
- Redacted Stripe Checkout screenshot showing the preview copy/link.
- Redacted browser automation result showing the preview opened in a new tab.
- Redacted preview header/hash/byte-count comparison.
- Redacted paid return/reopen checks.
- Limited and full parity counts.
- Fresh validation-approved `mail_order_id` for Fulfillment only when both
  recipient and return validation are approved.

## Decision

If Stripe Checkout owns the preview link and the original Checkout tab remains
payable after preview, keep the tiny code slice. If the preview link is
sanitized, blocked, or makes payment unreliable after returning to Checkout,
revert the Stripe custom-text placement and keep launch behavior unchanged.
