# Lob Letter Rendered Proof - 2026-06-02

Status: implementation evidence recorded; real Lob visual proof is blocked in
this worktree until an operator supplies Lob test credentials.

## Scope

This record covers the launch-blocker mailpiece rendering slice:

- choose the deterministic app-generated PDF path;
- keep production mailpiece source in the repository;
- send `address_placement=top_first_page` explicitly;
- reserve first-page space for Lob's address/window/barcode area;
- remove duplicated recipient address content from the PDF body;
- use the fulfillment request sender/return address as Lob `from`;
- keep configured return address only as a safety fallback;
- preserve live-send guards.

Live sends were not enabled. Worker loop mode was not started.

## Implementation Evidence

Launch path: deterministic app-generated PDF from `internal/render`, submitted
to Lob as multipart `file=letter.pdf`.

Renderer behavior:

- US letter PDF remains 8.5" x 11".
- First-page body starts at y=540 points, leaving a 252-point top band
  (3.5 inches) for Lob's top-first-page address/window/barcode placement.
- Subsequent pages start at the normal 1-inch top margin.
- PDF body content is built only from the user letter body.
- Recipient name/address and sender/return address are not rendered into the
  PDF body.
- Unsupported control characters are normalized before wrapping.
- Long words, long letters, blank bodies, special characters, page count, and
  deterministic content hash behavior are covered by render tests.

Lob request behavior:

- Letter requests send `address_placement=top_first_page`.
- Letter requests send `to[...]` from the fulfillment recipient boundary.
- Letter requests send `from[...]` from the fulfillment request sender/return
  address when present.
- Configured return address remains only a fallback for incomplete fulfillment
  requests.
- Admin verification output includes `mailpiece_renderer` and
  `address_placement` without printing addresses or letter content.

## Automated Checks

Local checks passed from the fulfillment worktree on 2026-06-02:

```bash
go test ./...
go vet ./...
```

New or updated tests cover:

- first-page body baseline below the Lob address reserve;
- no duplicated envelope address content in text or PDF artifacts;
- blank and short letters;
- long letters and deterministic page count;
- long unbroken words;
- special character escaping;
- Lob request `address_placement=top_first_page`;
- request-supplied `from` address precedence over configured fallback;
- admin Lob verification and explicit `submit-lob-test` proof fields.

## Lob Test-Mode Proof Command

Run this only in an operator environment with a Lob test key. Do not use a
`live_...` key, do not set `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`, and do not
start a worker loop.

```bash
export LOB_API_KEY="test_..."
export SNAILMAIL_RETURN_NAME="Snail Mail"
export SNAILMAIL_RETURN_ADDRESS=$'1 Return Way\nNew York, NY 10001'
export SNAILMAIL_FULFILLMENT_LIVE_SENDS=false

go run ./cmd/snailmail-admin fulfillment lob verify-test-submit \
  --confirm-lob-test-mode \
  --idempotency-key "lob-render-proof-<commit>-$(date -u +%Y%m%dT%H%M%SZ)" \
  --timeout-seconds 20
```

Expected safe output fields:

```text
lob_test_submission_verified=true
provider: lob
key_mode: test
live_sends_allowed: false
response_shape_valid: true
provider_submission_id: ltr_...
mailpiece_renderer: deterministic_app_pdf
address_placement: top_first_page
raw_status: rendered
status: accepted
idempotency_key: lob-render-proof-...
artifact_hash: sha256:...
page_count: 1
verified_at: ...
```

## Visual Acceptance Checklist

Inspect the Lob-rendered preview or downloaded PDF for the redacted test-mode
letter id in the operator environment. Shared notes must not include full
addresses, letter body text, checkout URLs, provider secrets, or unredacted
provider ids.

Accept only if:

- Lob shows the address block at the top of page one.
- No letter body content appears in or under the top address/window/barcode
  area.
- The body starts below the reserved band and is readable at printed scale.
- The PDF body does not duplicate recipient address lines.
- Page count matches the command output.
- Typography, wrapping, and pagination look calm and professional enough for a
  real received letter.

## Local Provider Proof Status

The real Lob proof command was not run from this worktree because no Lob test
credentials were available locally:

```text
env_local_present=false
env_present=false
lob_test_key_available=false
```

Next operator action: rerun the command above after this branch is available in
an environment with a Lob `test_...` key, then append redacted visual acceptance
evidence to this record.
