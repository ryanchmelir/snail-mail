# Lob Letter Rendering Contract

Status: current production renderer implements the carrier-page basic Letter
contract described below.

This document defines the production mailpiece contract for stamps.sh letters.
The goal is a reliable, professional, boring-in-the-best-way letter layout that
works with Lob's envelope/address machinery every time.

## Source Facts

- Lob standard 8.5" x 11" letters of 6 sheets or fewer use a standard #10
  double-windowed envelope.
- Lob's default letter `address_placement` is `top_first_page`; Lob prints the
  address information at the top of the first supplied page, so our creative
  must leave room for that address block.
- Lob's letter template marks a red overlay area that will be printed over our
  artwork to hold address and barcode information. The template states the red
  area is 3.15" wide by 2" high, placed 0.6" from the left edge and 0.84" from
  the top edge. Any content underneath that area will be covered.
- Lob also warns that letters may shift in the envelope during transit, so
  sensitive content should not be placed near the window area.
- `address_placement=insert_blank_page` inserts an extra address page and adds
  a charged page. It is not the default launch layout.
- Lob's Handlebars templates must be created through the Templates API with
  `engine=handlebars`; the Dashboard UI is not the source of truth for creating
  Handlebars templates.
- Lob rendering can fail when HTML references inaccessible assets such as
  remote fonts or images. A production renderer should avoid remote assets or
  prove them through repeated Lob test-mode rendering.

Sources:

- Lob Letters design specs: https://help.lob.com/print-and-mail/designing-mail-creatives/mail-piece-design-specs/letters
- Lob standard letter envelope specs: https://help.lob.com/print-and-mail/designing-mail-creatives/mail-piece-design-specs/letter-envelopes
- Lob standard letter template PDF: https://s3-us-west-2.amazonaws.com/public.lob.com/assets/templates/letter_template.pdf
- Lob Handlebars templating docs: https://help.lob.com/print-and-mail/designing-mail-creatives/maximizing-engagement/dynamic-personalization/advanced-templating-handlebars
- Lob rendering errors docs: https://help.lob.com/print-and-mail/designing-mail-creatives/creative-formatting/rendering-errors

## Current App Reality

The current app does not submit a Lob Dashboard template for the production
letter body. It renders a deterministic PDF artifact in `internal/render` and
Fulfillment submits that artifact as `file=letter.pdf` to `/v1/letters`.

Implementation note: the launch path is deterministic app-generated PDF. The
renderer now generates a clean carrier page as PDF page 1, starts the
customer-written letter on PDF page 2, and fulfillment sends
`address_placement=top_first_page` explicitly. The previous Lob test-mode
visual proof record is `docs/lob-letter-rendered-proof-2026-06-02.md`; the
carrier-page renderer still requires a fresh Lob test-mode rendered proof after
deployment.

Therefore, experimenting in the Lob Dashboard can help us understand Lob's
preview behavior, but it cannot be accepted as the production launch path unless
the application is changed to submit `template_id`, `template_version_id`, and
`merge_variables`.

## Product Decision

The launch-critical mailpiece should be versioned in the repository and tested
as application code.

Do not rely on a hand-edited Lob Dashboard template for production launch.

Acceptable production paths:

1. Deterministic app-generated PDF, submitted to Lob as `file=letter.pdf`.
2. Lob API-created template, versioned from repo source, created through the
   Templates API, compiled through Lob's Template Compilation API, then submitted
   by `template_id` and `merge_variables`.

Default launch recommendation: deterministic app-generated PDF. It gives us the
most control, avoids remote HTML/font asset failures, keeps the approved artifact
stable, and matches the current fulfillment boundary.

## Current Contract: Carrier Page

The basic Letter product generates a carrier-page mailpiece while keeping Lob as
the fulfillment provider and keeping `address_placement=top_first_page`.

Accepted contract:

- Page 1 is a clean mailing cover/carrier page.
- The customer-written letter starts on page 2.
- Page 1 is not a marketing page and not a brand splash.
- Page 1 includes a centered black carrier block outside Lob's
  address/window/barcode areas: `A letter for {recipient} from {sender}` and
  `Sent {Month Day, Year} via stamps.sh`.
- The carrier block preserves user-entered sender and recipient name casing.
- No corner watermark or footer mark should appear on the carrier page or
  customer body pages.
- Customer-facing page count and price are based on written letter pages, not
  carrier/mailpiece pages.
- A one-page customer letter remains a one-page letter send to the customer,
  even though the Lob mailpiece PDF contains a carrier page plus the written
  page.

Rationale:

- Lob standard letters use a double-window envelope and provider/postal marks.
- Writing body text around the first-page address block makes the opened letter
  feel mechanical.
- `insert_blank_page` would add an extra charged provider page that we do not
  own as product design.
- Owning page 1 keeps the exact app-generated preview while making the physical
  letter feel intentional.

The detailed PRD and implementation slice live in
`docs/future-mail-product-direction-prd.md`.

## Preview Product Decision

The launch preview source of truth is the generated PDF artifact, not a terminal
approximation and not the Lob Dashboard.

Preview decisions:

- Keep `address_placement=top_first_page` as the default launch layout.
- Treat `address_placement=insert_blank_page` as an explicit proof/fallback
  variant only. It may make our supplied PDF pages more visually isolated, but
  Lob charges for the extra page and the recipient receives an extra address
  page before the actual letter.
- The terminal preview remains a confirmation surface: selected recipient,
  sender, address-check state, page count, price, mail reference, and a readable
  text preview of the generated artifact.
- The exact visual preview should be a first-party, short-lived,
  `Cache-Control: no-store` PDF route that serves the same artifact bytes that
  checkout/payment and fulfillment will use.
- The payment/TUI surface may explain the visible first-page whitespace with a
  compact line such as `top gap = mailing window`. Do not print explanatory
  copy inside the reserved band itself.
- `/pay` may also show or link the same exact PDF preview before sending the
  user to hosted Stripe Checkout.
- Terminal image/PDF protocols such as Kitty graphics, iTerm images, or Sixel
  are optional experiments only. They are not the launch source of truth because
  support is inconsistent across terminals and SSH clients.

Acceptance rule: a paid user must have a reasonable way to inspect the exact PDF
artifact before payment, and the artifact inspected must be the artifact tied to
the payment and fulfillment boundary.

## Layout Contract

Letter format:

- US letter, 8.5" x 11".
- Black and white for launch unless a color proof is explicitly approved.
- Single-sided for launch unless double-sided pricing and preview behavior are
  explicitly approved.
- `address_placement=top_first_page` should be sent explicitly.

Current first-page carrier renderer:

- Page 1 reserves Lob's address/window/barcode areas and contains no customer
  body text.
- Page 1 may include only quiet carrier-page content that is safe outside Lob's
  no-ink/window areas.
- Current carrier-page content is a centered black block:
  `A letter for {recipient} from {sender}` and
  `Sent {Month Day, Year} via stamps.sh`.
- Page 1 should not include a corner watermark or footer mark.
- Customer body text starts on page 2.
- The recipient address is not duplicated in our content. Lob receives the
  recipient through the Letter API `to` address and prints the envelope-window
  address.
- The return address is supplied through the Letter API `from` address, not
  hand-composed in the letter body.

Subsequent pages:

- Use normal content margins. The first-page address reserve must not carry
  forward to page 2+.
- Page breaks must be deterministic.
- No orphaned line should be produced by renderer bugs; long words and long
  lines must wrap safely.

Typography:

- Launch-safe option: built-in PDF font with no remote dependency.
- Preferred on-brand option: embedded font inside the generated PDF. Do not rely
  on Lob fetching a remote font URL unless rendering-error tests prove the asset
  path is stable.
- Body text should be readable as a normal personal letter, not cramped terminal
  output. Monospace may be used if it is embedded and visually accepted, but it
  must not make the letter feel like a debug log.

Branding:

- Keep branding extremely small and textual.
- Current launch branding is only the `via stamps.sh` text in the centered
  carrier block.
- Do not ship a corner watermark, footer mark, or top-right mark without a new
  Lob-rendered visual proof and product approval.
- If a mark is placed in the first-page reserved band, it must not overlap Lob's
  red address/barcode area or the visible envelope-window areas. This requires a
  Lob-rendered proof before acceptance.
- Top-right branding in the first-page reserved band remains a future proofed
  variant, not the default launch path. The main product magic is the sender
  using SSH; the received letter should feel calm, legible, and intentional.

## Render Contract

The renderer must accept plain text input and produce a stable PDF artifact:

- preserve paragraph breaks;
- normalize unsupported control characters;
- escape PDF text safely;
- wrap long lines deterministically;
- paginate deterministically;
- record mailpiece PDF page count, customer-written page count, byte count,
  content hash, and preview lines;
- keep preview and submitted artifact tied to the same bytes;
- never include checkout URLs, invite codes, provider IDs, internal IDs, or
  hidden operator metadata in the user-visible letter body.

The TUI Preview may show the final selected recipient and return address as
confirmation UI, but the PDF body sent to Lob must not duplicate the Lob address
window block.

## Page Count Semantics

The repo deliberately separates two page-count meanings:

- `RenderedArtifact.PageCount` is the Lob/mailpiece PDF page count. It includes
  the carrier page and is used for artifact/hash and fulfillment validation.
- `RenderedArtifact.WrittenPageCount` is the customer-written letter page count.
  It excludes the carrier page and is used for customer quote, Stripe Checkout
  description/metadata, `MailOrder.PageCount`, and `PaymentIntent.PageCount`.
- Admin/support output may show both `customer_letter_page_count` and
  `mailpiece_pdf_page_count`. These counts are safe operational evidence and do
  not expose addresses, body text, provider IDs, checkout URLs, or secrets.

## Test Requirements

Automated tests:

- Golden PDF/text metadata for a normal one-page letter.
- Golden proof for a letter long enough to paginate.
- First-page body baseline starts below the reserved address band.
- Page 2+ body baselines use normal margins, not the first-page address
  reserve.
- No body text is emitted inside the first-page address/barcode reserve.
- The centered carrier block is present outside Lob's address/window/barcode
  areas.
- Recipient address is not duplicated in the PDF body.
- Special characters are escaped without corrupting the PDF.
- Long unbroken words wrap safely.
- Blank or whitespace-only bodies do not create malformed PDFs.
- Page count and price inputs match the generated artifact.

Provider proof:

- Submit one Lob test-mode letter with `address_placement=top_first_page`.
- Inspect the Lob-rendered proof or downloaded PDF.
- Confirm the address block is at the top and no content is covered.
- Confirm the first page looks professional at normal printed scale.
- Confirm no private body/address text is copied into shared docs or tickets.

Physical proof before public live send:

- Send one owner-approved live physical letter to an owner-controlled address.
- Inspect the received envelope and paper.
- Confirm address-window alignment, barcode cleanliness, body placement,
  typography, page count, folding, and overall quality.
- Record pass/fail without storing full addresses or letter content in shared
  docs.
- Use
  `docs/fulfillment-owner-controlled-physical-proof-runbook-2026-06-02.md`
  for the prepared operator path. Do not execute it until preview-route staging
  proof, production Lob posture, central logs, and explicit principal/product
  approval are complete.

## Ownership

Primary owner: Fulfillment / Rendering.

Supporting owners:

- TUI: preview confirmation only; do not invent provider layout rules.
- Public Web: public copy and route polish only; not the owner of the mailed
  artifact.
- Platform: deploy proof and production Lob account/webhook/secret posture.
- Launch Ops / Trust: owner physical proof checklist and support implications.

If the current team cannot implement a professional deterministic renderer, hire
or assign a short specialist slice for document rendering / print production.
This is not decorative polish. A bad received letter breaks the product.
