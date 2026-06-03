# Fulfillment Lob Test-Mode Rendered Letter Proof v37 - 2026-06-03

Status: accepted for Lob test-mode rendered-letter proof. Live sends remained
disabled.

This record preserves redacted evidence for the explicit 3-page paid order
handoff from Web Checkout. It intentionally omits full addresses, letter body
text, checkout URLs, checkout tokens, provider secrets, raw provider IDs,
provider URLs, invite codes, database URLs, screenshots, and PDF bytes.

## Target

```text
Fly app: snailmail-staging
Observed Fly release version: v37
Observed API/SSHD state: started, checks passing
Health: /healthz ok
Source commit under Web Checkout proof: 1db209d
Mail order under proof: order_85e4abf882c932de7f262497413411d5
Fulfillment submission created: fulfill_fc8c059820758d21f42477c4b778faac
```

Source handoff:
`docs/staging-stripe-checkout-preview-link-proof-1db209d-2026-06-02.md`

## Runtime Guardrails

Redacted runtime posture from the API process:

```text
admin_present=true
lob_key_mode=test
payment_read_model=order_attempt
address_provider=lob
fulfillment_enabled=false
live_sends_enabled=false
worker_loop_enabled=false
fulfillment_provider=fake
configured_return_name_present=false
configured_return_address_present=false
configured_fulfillment_from_name_present=false
configured_fulfillment_from_address_present=false
```

Fulfillment commands explicitly set `SNAILMAIL_FULFILLMENT_PROVIDER=lob` for
this one-order proof path only. The worker loop was not started. No broad queue
claim or broad order scan was run.

## Paid Order Detail

Read-only order detail was run for the explicit order only.

Redacted result:

```text
payment_order_detail=true
lookup: order_id
mail_order_status: paid
letter_state: payment_authorized
payment_attempt_status: paid
payment_provider: stripe
payment_intent_status: succeeded
payment_intent_artifact_match: true
rendered_artifact_id: artifact_4954a74ed0f4fc2cbeb29c0b0660f114
rendered_artifact_hash: sha256:87c361bc2eea8f81fee7fb8e1da1eeb3c8e380955b5f60faeee655afdada43ad
rendered_artifact_page_count: 3
rendered_artifact_byte_count: 7821
artifact_matches_order: true
artifact_matches_submission: false
fulfillment_submission_id: -
fulfillment_provider_submission_id_present: false
recipient_validation_approved: true
recipient_validation_provider: lob
recipient_address_summary_provider_mode: test
return_validation_approved: true
return_validation_provider: fake
ready_to_queue_lob_test_submission: true
ready_for_lob_test_paid_preflight: false
preflight_issue_count: 1
preflight_issue: fulfillment_submission_missing
```

## Queue Boundary

Dry-run for the explicit order:

```text
fulfillment_queue_paid_order=true
mode: dry-run
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
rendered_artifact_page_count: 3
created: false
fulfillment_submission_id: -
ready_to_queue_lob_test_submission: true
ready_for_lob_test_paid_preflight: false
queue_issue_count: 0
```

Apply for the explicit order:

```text
fulfillment_queue_paid_order=true
mode: apply
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
rendered_artifact_id: artifact_4954a74ed0f4fc2cbeb29c0b0660f114
rendered_artifact_hash: sha256:87c361bc2eea8f81fee7fb8e1da1eeb3c8e380955b5f60faeee655afdada43ad
rendered_artifact_page_count: 3
created: true
fulfillment_submission_id: fulfill_fc8c059820758d21f42477c4b778faac
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
ready_for_lob_test_paid_preflight: true
queue_issue_count: 0
```

Read-only detail by submission after queue apply:

```text
payment_order_detail=true
lookup: submission_id
mail_order_status: paid
letter_state: queued
payment_attempt_status: paid
payment_provider: stripe
payment_intent_status: succeeded
payment_intent_artifact_match: true
rendered_artifact_hash: sha256:87c361bc2eea8f81fee7fb8e1da1eeb3c8e380955b5f60faeee655afdada43ad
rendered_artifact_page_count: 3
artifact_matches_order: true
artifact_matches_submission: true
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
fulfillment_lease_owner: -
recipient_validation_approved: true
return_validation_approved: true
ready_for_lob_test_paid_preflight: true
preflight_issue_count: 0
```

## Lob Test Submit

Only the explicit submission was submitted to Lob test mode:

```text
lob_test_submission_submit=true
submission_id: fulfill_fc8c059820758d21f42477c4b778faac
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
before_status: pending
after_status: submitted
provider_submission_id_present: true
provider_submission_id_redacted: ltr_...0529
mailpiece_renderer: deterministic_app_pdf
address_placement: top_first_page
fulfillment_attempt_count: 0
rendered_artifact_id: artifact_4954a74ed0f4fc2cbeb29c0b0660f114
rendered_artifact_hash: sha256:87c361bc2eea8f81fee7fb8e1da1eeb3c8e380955b5f60faeee655afdada43ad
rendered_artifact_page_count: 3
rendered_artifact_byte_count: 7821
lob_request_attempted: true
```

Read-only provider inspection:

```text
provider_inspection_supported: true
provider_inspection_provider: lob
provider_inspection_lookup_mode: provider_submission_id
provider_inspection_found: true
provider_inspection_match_count: 1
provider_inspection_submission_id: ltr_...0529
provider_inspection_raw_status: rendered
provider_inspection_status: accepted
provider_inspection_checked_at: 2026-06-03T01:37:34Z
provider_inspection_message: found Lob letter by provider submission id
```

Result: Lob raw status `rendered` mapped cleanly to app/provider inspection
status `accepted`.

## Rendered PDF Download

The Lob-rendered PDF was downloaded in the operator environment with the
staging Lob `test_...` key. The helper printed only redacted shape fields:

```text
lob_letter_fetch=true
provider_submission_id_redacted: ltr_...0529
object: letter
raw_status: rendered
url_present: true
address_placement: top_first_page
mail_type: usps_first_class
to_present: true
from_present: true
metadata_keys: artifact_hash,letter_id,rendered_artifact_id,user_id
downloaded_pdf_bytes: 49729
downloaded_pdf_sha256: sha256:06c58dd4a7391a0a1ee35ec694ce2bf4c2c271efe700473b153b0248cf0f86a1
```

Because all configured return/fallback address env values were absent and Lob
returned `from_present=true`, the `from` data for this proof came from the
fulfillment request path. Lob also returned `to_present=true` for the
request-supplied recipient.

Local file inspection:

```text
downloaded_pdf_pages: 3
downloaded_pdf_format: PDF 1.7
```

## Visual And Text Checks

The downloaded Lob-rendered PDF was rendered locally to page images for
operator inspection. The page images were not committed.

Raster check at 2x scale:

```text
page_image_size: 1224x1584
first_page_reserve_threshold_px: 468
page_1_lob_address_and_barcode_rows_px: 128-392
page_1_first_body_row_px: 490
page_2_first_body_row_px: 130
page_3_first_body_row_px: 130
page_1_footer_dark_pixels: 960
page_2_footer_dark_pixels: 960
page_3_footer_dark_pixels: 960
```

Text extraction check, without preserving body or address text:

```text
text_check_page_count: 3
page_1_recipient_window_marker_occurrences: 1
page_2_recipient_window_marker_occurrences: 0
page_3_recipient_window_marker_occurrences: 0
page_1_brand_marker_occurrences: 1
page_2_brand_marker_occurrences: 1
page_3_brand_marker_occurrences: 1
```

Visual acceptance:

- Pass: page 1 body starts below the first-page Lob address/window/barcode
  reserve.
- Pass: Lob address/window/barcode content does not cover body content.
- Pass: pages 2 and 3 start at normal body margins; the first-page vertical
  reserve is not carried forward.
- Pass: the small `stamps.sh` footer mark is present once per page, placed at
  the bottom right, and visually quiet.
- Pass: the recipient address block appears in the Lob-owned window area only;
  it is not duplicated in the body.
- Pass: request-level `to` and `from` data are present in Lob's rendered test
  letter.

## Guardrails Held

- Queue apply was run exactly once for
  `order_85e4abf882c932de7f262497413411d5`.
- `submit-lob-test` was run exactly once for
  `fulfill_fc8c059820758d21f42477c4b778faac`.
- No broad order scan was run.
- No worker loop was started.
- No live sends were enabled.
- No live Lob mail was submitted.
- No provider retry or automatic retry was run.
- No raw provider ID, full address, letter body, checkout URL, checkout token,
  provider URL, database URL, secret, screenshot, or PDF bytes were committed
  or preserved in this record.
