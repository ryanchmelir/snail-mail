# Future Mail Product Direction PRD

Status: product direction accepted; immediate carrier-page slice implemented in
the application renderer.

Last updated: 2026-06-04

This document records the future product direction for stamps.sh mail products
and the vendor landscape that informed the decision. It is intentionally high
level. The launch product remains a basic US letter, sent from SSH, with Lob as
the address verification authority and current letter fulfillment provider.

## Product Thesis

stamps.sh should make physical mail feel as simple as a terminal command while
preserving the human feeling of receiving real mail.

The launch product is not a marketing automation tool and not a bulk-mail
platform. The first product lane is a personal letter:

- type a letter in SSH;
- verify the sender and recipient addresses;
- preview the exact mailpiece;
- pay;
- send real mail.

Future product lanes should expand what kind of mail can be sent, not dilute
the clarity of the first lane.

## Immediate Basic Letter Decision

Lob remains the launch provider for the basic Letter product.

For the immediate product polish slice:

- Keep `address_placement=top_first_page`.
- Treat page 1 as an intentional mailing cover/carrier page.
- Start the customer-written letter body on physical/PDF page 2.
- Do not make page 1 a marketing page.
- Do not make page 1 primarily a stamps.sh brand page.
- Include a centered black carrier block:
  `A letter for {recipient} from {sender}` and
  `Sent {Month Day, Year} via stamps.sh`.
- Preserve user-entered sender and recipient name casing.
- Do not print a corner watermark or footer mark on carrier or body pages.
- Customer-facing page count and price are based on customer-written letter
  pages, not carrier/mailpiece pages.
- A one-page customer letter remains a one-page letter send to the customer,
  even though the Lob PDF mailpiece contains the carrier page plus the written
  page.

Implementation status:

- The deterministic app-generated PDF now has a carrier page as mailpiece page
  1, includes the centered carrier block, and starts written content on page 2.
- The persisted rendered artifact stores both mailpiece PDF page count and
  customer-written page count.
- Customer quote, Stripe Checkout description/metadata, `MailOrder.PageCount`,
  and `PaymentIntent.PageCount` use customer-written pages.
- Fulfillment and `/pay/{token}/preview` remain tied to the exact mailpiece PDF
  artifact hash and bytes.

Rationale:

- Lob standard letters use a double-window envelope, so the first physical page
  already carries provider/postal mechanics.
- Trying to write body text around that area makes the opened letter feel more
  mechanical.
- `insert_blank_page` solves address placement but creates a blank/provider
  cover page we do not own and charges for the extra page.
- Owning page 1 lets us keep the exact PDF preview, keep `top_first_page`, and
  make the received letter feel intentional.

Cost note:

- Lob currently lists Developer B&W First Class letters at `$1.029` and B&W
  additional PDF pages at `$0.10`; over 6 sheets adds an extra fee. The carrier
  page is therefore cheap enough to absorb in the current `$2.99` base price for
  normal short letters, but pricing/margin should be revisited when volume data
  exists.

Sources:

- Lob letter `address_placement` docs:
  https://lobapi.zendesk.com/hc/en-us/articles/42406569854611-Letters
- Lob pricing details:
  https://help.lob.com/print-and-mail/ready-to-get-started/pricing-details
- Lob letter envelope specs:
  https://help.lob.com/print-and-mail/designing-mail-creatives/mail-piece-design-specs/letter-envelopes
- Lob production mark/artboard docs:
  https://lobapi.zendesk.com/hc/en-us/articles/42406517966739-Artboard-layout

## Future Catalog Direction

The current Write home page should eventually become a compact mail catalog.
The user should pick what they are sending before entering product-specific
composition.

Candidate lanes:

- `Letter`: Lob-backed typed letter, the launch/default lane.
- `PDF`: user supplies a finished PDF; stamps.sh adds the required mailing
  carrier mechanics and sends it.
- `Postcard`: likely Lob-backed, image/text composition, faster/lower-cost
  casual mail.
- `Card`: catalog templates such as thank-you, birthday, anniversary, sympathy,
  congratulations, holiday, and general note cards.
- `Handwritten Letter`: premium lane fulfilled by a handwritten-note vendor,
  likely not exact-PDF.
- `Handwritten Card`: premium card lane using handwritten-note vendors.
- `Certified Letter`: serious/business lane using Lob or another transactional
  mail provider, only after the basic product is stable.
- `International Letter`: future expansion after domestic US flows are stable.

The catalog should keep the terminal product simple:

- choose mail type;
- compose or upload;
- verify addresses;
- preview;
- pay;
- send.

## Provider Strategy

Lob remains the US address verification authority. Do not build a competing
deliverability engine. Other fulfillment providers may be added per product
lane, but address validation should continue leaning on Lob unless a future
provider proves a better address-verification product.

Provider additions should be product-specific:

- Lob remains the basic Letter provider for now.
- A postcard lane can start with Lob.
- A PDF-upload lane can start with Lob.
- Handwritten lanes should use a specialist handwritten vendor.
- Cards may use Lob, Postable, Handwrytten, Simply Noted, or another catalog
  vendor depending on desired physical quality and API fit.

## Vendor Landscape

### Lob

Best current fit for:

- basic typed letters;
- PDF mailpieces;
- postcards;
- certified mail exploration;
- US address verification.

Relevant facts:

- Supports `top_first_page` and `insert_blank_page` address placement for
  letters.
- `insert_blank_page` inserts a blank address page and charges for the extra
  page.
- Standard letters of 6 sheets or fewer use a plain #10 double-windowed
  envelope that cannot be customized by default.
- Custom envelopes exist only as a higher-edition/Enterprise path and must be
  ordered into inventory before use.
- Lob production QR/sequence marks on letter pages are quality-control marks and
  cannot be removed.

Risks:

- Default envelope feels business-like.
- Production marks lower perceived warmth.
- Custom envelopes are not a realistic near-term launch dependency.

Sources:

- https://lobapi.zendesk.com/hc/en-us/articles/42406569854611-Letters
- https://help.lob.com/print-and-mail/designing-mail-creatives/mail-piece-design-specs/letter-envelopes
- https://lobapi.zendesk.com/hc/en-us/articles/42406517966739-Artboard-layout
- https://help.lob.com/print-and-mail/ready-to-get-started/pricing-details

### PostGrid

Best candidate for:

- future Lob-like transactional mail comparison;
- PDF and HTML letters;
- potential provider replacement or redundancy evaluation.

Relevant facts:

- Print & Mail API supports letters, postcards, and cheques/checks.
- Supports test and live keys; test mode does not send mail.
- Letter content can be HTML or PDF.
- Supports `addressPlacement` values `top_first_page` and `insert_blank_page`.
- PostGrid says it can automatically cancel orders when content appears under
  the address region.
- Supports tracking states and US intelligent-mail tracking.

Risks:

- Needs a real vendor bake-off; do not assume physical quality is better than
  Lob until proofs are inspected.
- Address validation behavior differs from Lob, so Lob should remain our AV
  source unless deliberately replaced.

Source:

- https://docs.postgrid.com/

### Postalytics

Best candidate for:

- designed/custom envelope direct mail;
- campaign-style postcards/letters;
- future catalog lanes where presentation matters more than pure transactional
  simplicity.

Relevant facts:

- Direct Mail API supports postcards, letters, self-mailers, templates,
  contacts, campaigns, and webhooks.
- Custom envelopes can be designed/proofed, then ordered and stored in
  inventory.
- Custom envelope flow supports #10 single-window custom envelopes with
  front/back design, but envelopes must be ordered in advance.
- Published support material says custom envelope orders normally take 2-3
  weeks.

Risks:

- More campaign/direct-mail-platform shaped than single-letter transactional
  API shaped.
- Custom-envelope inventory introduces setup time and operational planning.

Sources:

- https://www.postalytics.com/direct-mail-api/
- https://support.postalytics.com/support/solutions/articles/70000600473-how-to-create-custom-envelopes
- https://www.postalytics.com/blog/docs/home/direct-mail-creative-templates/how-to-order-custom-envelopes/
- https://www.postalytics.com/direct-mail-pricing/

### Click2Mail

Best candidate for:

- envelope-format exploration;
- certified/letter/flat alternatives;
- possible operational fallback where envelope options matter more than modern
  API ergonomics.

Relevant facts:

- Offers #10 dual-window or open-faced envelopes for letters and certified
  letters.
- Offers 9" x 12" flat envelopes and 6" x 9" envelopes for certain formats.
- Has an "Easy Letter" style with picture/open-faced window options.

Risks:

- Likely less polished developer/product experience than Lob.
- Needs hands-on API and physical proof before any product commitment.

Sources:

- https://support.click2mail.com/article/395-envelope-options
- https://support.click2mail.com/article/451-10-envelope-options

### Handwrytten

Best candidate for:

- premium handwritten card lane;
- premium handwritten note/letter lane;
- gift-like or relationship-oriented mail.

Relevant facts:

- API sends personalized handwritten cards.
- Supports handwriting styles and logo customization.
- Has test mode where orders are accepted but not fulfilled.
- Uses handwriting robots/real pen style; not an exact-PDF letter replacement.

Risks:

- Better for notes/cards than arbitrary multi-page PDF letters.
- Product UX would need to set expectations: handwritten lane is a different
  product, not a fancier version of exact PDF.

Sources:

- https://www.handwrytten.com/api/
- https://www.handwrytten.com/

### Simply Noted

Best candidate for:

- handwritten notes/cards/letters;
- premium personal mail;
- possible API/Zapier-driven handwritten lane.

Relevant facts:

- Offers handwritten notes, cards, and letters at scale.
- Uses RESTful API/Zapier automation.
- Supports custom card/stationery paths and credit-based pricing.

Risks:

- Needs API proof, pricing proof, and physical proof.
- Like Handwrytten, it is a separate premium lane rather than a basic Letter
  replacement.

Sources:

- https://simplynoted.com/
- https://simplynoted.com/pages/api-automation

### Postable

Best candidate for:

- card catalog lane;
- contacts/cards/mailings workflows.

Relevant facts:

- API manages contacts, creates cards, and organizes mailings.
- Better fit for card/catalog products than arbitrary typed letters.

Risks:

- Need proof of API fulfillment, template catalog fit, cost, and physical
  quality before choosing it for cards.

Source:

- https://docs.postable.com/

## Immediate Slice: Lob Carrier-Page Basic Letter

Primary team: Fulfillment / Rendering.

Supporting teams:

- TUI/UX for any preview/review copy changes required by the new page-count
  model.
- Web Checkout for Stripe product description/metadata if page-count fields
  split.
- Platform only for deploy/proof after implementation.

Branch:

`codex/lob-letter-carrier-page`

Worktree:

`/Users/ryanchmelir/Documents/GitHub/snail-mail-lob-carrier-page`

Assignment:

Implement the new basic Letter mailpiece contract:

- Keep Lob submission mode as `address_placement=top_first_page`.
- Generate a carrier page as physical/PDF page 1.
- Start customer-written letter body on physical/PDF page 2.
- Keep the carrier page clean, personal, and non-marketing.
- Include the centered black carrier block:
  `A letter for {recipient} from {sender}` and
  `Sent {Month Day, Year} via stamps.sh`.
- Preserve user-entered sender and recipient name casing.
- Do not include a corner watermark or footer mark.
- Keep customer-facing "letter pages" and price based on written body pages,
  not carrier/mailpiece pages.
- Preserve exact preview: `/pay/{token}/preview` serves the exact PDF submitted
  to Lob.
- Preserve Stripe Checkout `Letter Preview` behavior.

Implementation requirements:

- Introduce or clearly derive separate counts for:
  - customer-written letter pages;
  - Lob/mailpiece PDF pages.
- Do not let the carrier page inflate the customer-visible price.
- Keep artifact hashes tied to the exact mailpiece PDF.
- Ensure support/admin output can show mailpiece page count safely when useful.
- Ensure fulfillment guardrails compare against the new mailpiece artifact, not
  the customer-facing page count alone.
- Avoid adding provider-specific copy to customer surfaces.

Suggested carrier-page content:

- no customer body text;
- no recipient address duplication from our renderer;
- no marketing pitch;
- a centered black carrier block outside Lob no-ink/window areas:
  `A letter for {recipient} from {sender}` and
  `Sent {Month Day, Year} via stamps.sh`;
- no corner watermark or footer mark.

Required automated tests:

- A one-page written letter renders a two-page mailpiece PDF.
- Customer-facing quote for that one-page written letter remains `$2.99`.
- Stripe Checkout description remains `1 page letter` for that case.
- Lob receives the two-page mailpiece artifact with
  `address_placement=top_first_page`.
- Body text starts on PDF page 2.
- Page 2+ body pages use normal margins.
- Page 1 contains no customer body text.
- The centered carrier block appears on page 1.
- No corner watermark or footer mark appears on page 1 or body pages.
- Recipient address is not duplicated in rendered body content.
- Long letters paginate with carrier page plus normal body pages.
- Support/admin output does not leak full addresses or body content while
  showing safe page-count evidence.

Required proof:

- Staging with Lob test mode.
- Fresh paid order.
- Worker auto-submits to Lob test mode.
- Download/inspect Lob-rendered PDF.
- Verify:
  - carrier page is page 1;
  - actual letter starts on page 2;
  - address/window/barcode area is respected;
  - page 2+ margins are normal;
  - footer is page 1 only;
  - no duplicated recipient address in body;
  - provider status maps to accepted/rendered.

Do not change:

- Lob as address verification authority.
- Production live-send guard semantics except through normal deploy posture.
- Stripe mode/secrets.
- Public pricing copy unless the customer-visible page-count copy requires a
  small clarification.
- Future catalog UI. This slice is only the basic Letter mailpiece contract.
