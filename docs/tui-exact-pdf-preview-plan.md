# TUI Exact PDF Preview Plan

Status: design note only. No implementation in this slice.

This note narrows the TUI behavior for exact PDF preview. It follows
`docs/lob-letter-rendering-contract.md`: the launch preview source of truth is
the generated PDF artifact served by a first-party, short-lived, no-store route.
The terminal remains a summary and confirmation surface.

## Product Model

- TUI Preview and Review show a readable confirmation: recipient, sender,
  final address state, page count, price, mail reference when available, and a
  text preview.
- Exact visual inspection happens outside the terminal through a first-party PDF
  URL for the same artifact bytes used by payment and fulfillment.
- The launch TUI should not render PDF pages, images, Sixel, Kitty graphics, or
  iTerm image protocols as the source of truth. Those can be experiments later,
  but they must not replace the browser/PDF artifact path.

## Proposed Command

Use a contextual footer action:

```text
v view pdf
```

Rules:

- Show `v view pdf` only when the current app read model exposes an exact PDF
  preview URL for the current artifact/order/payment context.
- Do not show `v view pdf` for unresolved address work, missing artifacts, or a
  draft that has not produced a stable PDF artifact.
- Keep `tab`/`esc` progression intact. `v` is an activation command, not a
  navigation step.
- `v` should open or present the first-party URL through the same terminal-safe
  pattern already used for payment links. If the terminal can hyperlink safely,
  use OSC 8 as progressive enhancement; otherwise show a short first-party URL
  that can be copied cleanly.
- If copy behavior is offered, prefer the existing `y copy` pattern as a
  progressive enhancement using OSC 52 with a visible fallback. Do not make copy
  required to inspect the PDF.

## Required App Boundary

TUI should consume an app/read-model contract instead of building URLs or
touching artifact storage directly.

Minimum shape needed:

```text
exact_pdf_preview_url
expires_at or ttl copy
artifact status: unavailable | rendering | ready
artifact label/reference suitable for customer copy
```

The URL must be:

- first-party, not a raw storage/provider URL;
- short-lived and scoped to the signed-in SSH/TUI user or payment session;
- served with `Cache-Control: no-store`;
- tied to the same artifact hash/reference used by checkout/payment and
  fulfillment.

If this read model is absent, TUI should omit `v view pdf` and keep Preview as
summary-only. It should not invent a storage path, provider URL, or terminal PDF
renderer.

## Screen Behavior

Preview:

- May show `v view pdf` once address state is resolved and the exact PDF
  artifact is ready.
- Must not show unresolved suggested address state.
- Continues to act as final summary before Review.

Review:

- May show `v view pdf` beside the payment action when the artifact is ready.
- Copy should make clear that the visible PDF is the exact letter being
  confirmed before payment.

Payment:

- May show `v view pdf` for the artifact tied to the current payment attempt.
- After paid state, it can remain available as `v view pdf` if the app read
  model still exposes the same artifact safely.
- It must not resurrect retry, continue-payment, or backup-link controls after
  trusted paid state.

Account Order Detail:

- Future receipt/order detail may expose `v view pdf` for paid or historical
  mail when an app read model authorizes it.
- Do not add this to saved-recipient, dashboard, or settings rows.

## Test Plan

- Footer does not show `v view pdf` when no exact preview URL is available.
- Footer shows `v view pdf` on Preview/Review only when the artifact is ready
  and address decisions are resolved.
- Activating `v` uses the app-provided URL and never constructs a raw
  storage/provider URL in TUI.
- Unsupported hyperlink/copy terminals degrade to a clean, copyable first-party
  URL without line-wrapping breakage.
- Preview never contains inline PDF/image rendering.
- Paid Payment and Account detail do not show retry/continue/backup payment
  controls merely because `v view pdf` is available.
