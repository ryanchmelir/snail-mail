# Lob Letter Rendered Proof - 2026-06-02

Status: Lob test-mode rendered proof accepted for the repo-owned mailpiece
renderer. Live sends remain disabled and unapproved.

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

The proof was therefore run in the Fly staging operator environment, where the
Lob key is available as a secret.

## Fly Staging Rendered Proof

Date: 2026-06-02

Environment:

```text
fly_app: snailmail-staging
fly_release_observed: v29
local_commit_under_proof: 7893090
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
lob_key_mode: test
configured_return_name_present: false
configured_return_address_present: false
```

The deployed release did not yet contain the merged sender/request-path
verification fix, so the current `main` admin binary for commit `7893090` was
built locally for Linux x86_64, uploaded to `/tmp` on the staging API machine,
and run one time against the staging Lob `test_...` secret. The staging app was
not redeployed, fulfillment was not enabled, live sends stayed disabled, and no
worker loop was started.

Command shape:

```bash
SNAILMAIL_RUN_MIGRATIONS=false \
SNAILMAIL_FULFILLMENT_ENABLED=false \
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false \
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false \
/tmp/snailmail-admin-render-proof-7893090 \
  fulfillment lob verify-test-submit \
  --confirm-lob-test-mode \
  --idempotency-key lob-render-proof-7893090-20260602T172343Z \
  --timeout-seconds 20
```

Redacted command result:

```text
lob_test_submission_verified=true
provider: lob
key_mode: test
live_sends_allowed: false
response_shape_valid: true
provider_submission_id: ltr_...c5ea
mailpiece_renderer: deterministic_app_pdf
address_placement: top_first_page
raw_status: processed
status: submitted
idempotency_key: lob-render-proof-7893090-20260602T172343Z
artifact_hash: sha256:ce72736c8f6828f25dec2bfd2f3223041fde23472e4a4fff45e92f2ae434cd3a
page_count: 1
verified_at: 2026-06-02T17:23:43Z
```

Read-only provider inspection and PDF download used the same staging Lob test
key and printed only redacted shape fields:

```text
provider_submission_id_redacted: ltr_...c5ea
object: letter
status: rendered
url_present: true
address_placement: top_first_page
mail_type: usps_first_class
metadata_keys: artifact_hash, letter_id, rendered_artifact_id, user_id
to_present: true
from_present: true
downloaded_pdf_bytes: 43326
```

Because `configured_return_name_present=false` and
`configured_return_address_present=false`, and because the merged verification
request still produced a Lob letter with `from_present=true`, the sender/return
data for this proof came from the fulfillment request path rather than the
configured fallback.

Visual and render checks:

```text
downloaded_pdf_pages: 1
rendered_png_size: 612x792
reserved_top_band_px: 234
body_group_min_y: 245
body_below_reserved_band: true
```

Visual acceptance:

- Pass: Lob rendered the address/window/barcode block at the top of page one.
- Pass: the letter body starts below the reserved top band.
- Pass: no body content is covered by Lob's address/window/barcode area.
- Pass: the PDF body did not duplicate the recipient address block; recipient
  address content appeared only in Lob's top address/window area.
- Pass: the page count was one page and matched the command output.
- Pass: typography and pagination were acceptable for the synthetic
  test-mode proof at normal letter scale.

Shared evidence intentionally omits full addresses, body text, checkout URLs,
provider secrets, and the raw provider id.
