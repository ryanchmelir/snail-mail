# Fulfillment Lob Test-Mode Rendered Letter Proof v35 One-Page Blocker - 2026-06-02

Status: blocked before queue apply. No fulfillment submission was created, no
Lob request was attempted, and no Lob-rendered PDF was downloaded.

This record preserves the fulfillment-side check of the fresh Web Checkout v35
paid order after the previous renderer-mismatch blocker. It intentionally omits
full addresses, letter body text, checkout URLs, provider secrets, raw provider
IDs, provider URLs, invite codes, database URLs, and PDF bytes.

## Target

```text
Fly app: snailmail-staging
Observed Fly release version: v35
Observed API/SSHD state: started, checks passing
Health: /healthz ok
Mail order under review: order_3cf3bf67da3e39d3383e579d5c93ad96
Source handoff: docs/staging-checkout-pdf-preview-proof-v35-2026-06-02.md
```

The order was the explicit paid order handed off by Web Checkout for the v35
Lob test-mode paid-order preflight. It was not queued or submitted by this
fulfillment proof attempt because its persisted rendered artifact is one page,
so it cannot prove the required page 2+ normal-margin behavior.

## Runtime Guardrails

Redacted runtime posture from the API process:

```text
admin_present=true
lob_key_mode=test
fulfillment_enabled=false
live_sends_enabled=false
worker_loop_enabled=false
fulfillment_provider=fake
```

The fulfillment commands below explicitly set
`SNAILMAIL_FULFILLMENT_PROVIDER=lob` for the one-order read-only and dry-run
paths only. `SNAILMAIL_FULFILLMENT_ENABLED=false`,
`SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`, and
`SNAILMAIL_FULFILLMENT_WORKER_LOOP=false` were preserved.

## Read-Only Order Detail

Command shape:

```sh
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app &&
    SNAILMAIL_RUN_MIGRATIONS=false
    SNAILMAIL_FULFILLMENT_PROVIDER=lob
    SNAILMAIL_FULFILLMENT_ENABLED=false
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
    ./snailmail-admin payments orders detail
      --order-id order_3cf3bf67da3e39d3383e579d5c93ad96"'
```

Redacted result:

```text
payment_order_detail=true
lookup: order_id
mail_order_status: paid
letter_state: payment_authorized
payment_attempt_status: paid
payment_provider: stripe
provider_intent_present: true
provider_checkout_session_present: true
provider_payment_intent_present: true
payment_intent_status: succeeded
payment_intent_artifact_match: true
rendered_artifact_format: application/pdf
rendered_artifact_hash: sha256:f2904e45493c4e795590a0bcdf75e0861d000f8feea6632d39a67d285c715925
rendered_artifact_page_count: 1
rendered_artifact_byte_count: 718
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

The order/payment/validation prerequisites are present, and no fulfillment
submission exists yet. The persisted artifact is one page, which fails the
current proof prerequisite for validating page 2+ margins.

## Queue Dry-Run

Command shape:

```sh
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app &&
    SNAILMAIL_RUN_MIGRATIONS=false
    SNAILMAIL_FULFILLMENT_PROVIDER=lob
    SNAILMAIL_FULFILLMENT_ENABLED=false
    SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
    SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
    ./snailmail-admin fulfillment queue paid-order
      --order-id order_3cf3bf67da3e39d3383e579d5c93ad96
      --dry-run"'
```

Redacted result:

```text
fulfillment_queue_paid_order=true
mode: dry-run
provider: lob
lob_test_key: true
fulfillment_enabled: false
live_sends_enabled: false
worker_loop_enabled: false
mail_order_status: paid
payment_attempt_status: paid
payment_provider: stripe
payment_provider_references_present: true
payment_intent_status: succeeded
rendered_artifact_hash: sha256:f2904e45493c4e795590a0bcdf75e0861d000f8feea6632d39a67d285c715925
rendered_artifact_page_count: 1
rendered_artifact_byte_count: 718
recipient_validation_id_present: true
return_validation_required: true
created: false
fulfillment_submission_id: -
fulfillment_provider_submission_id_present: false
ready_to_queue_lob_test_submission: true
ready_for_lob_test_paid_preflight: false
queue_issue_count: 0
operator_note: dry-run passed; apply once with confirmations to create one Lob test-mode pending submission
```

The dry-run proved the renderer-integrity boundary no longer blocks this order:
there was no `artifact_letter_render_mismatch`. Fulfillment still stopped
before queue apply because the proof requires a 2+ page artifact.

## Result

Not accepted as a Lob rendered-letter proof.

- No queue apply was run.
- No fulfillment submission was created.
- No `submit-lob-test` command was run.
- No Lob provider request was attempted.
- No provider submission ID exists from this run.
- No Lob-rendered PDF was available to inspect or download.
- Live sends stayed disabled.
- Worker loop stayed disabled.

## Remaining Proof Requirement

Web Checkout needs to hand off a fresh paid order created on the current
staging renderer with a persisted rendered artifact page count of at least two.
Fulfillment should then rerun the same explicit one-order path:

1. `payments orders detail --order-id <fresh-2-page-order-id>`
2. `fulfillment queue paid-order --order-id <fresh-2-page-order-id> --dry-run`
3. Queue exactly one Lob test-mode submission only if the dry-run has zero
   issues and `rendered_artifact_page_count >= 2`.
4. Submit only that explicit submission with `submit-lob-test`.
5. Download/inspect the Lob-rendered test PDF and verify:
   `address_placement=top_first_page`, request-level `to` and `from`, no body
   covered by the Lob address/window/barcode band, page 2+ starts at normal
   margins, the small `stamps.sh` footer mark is present and unobtrusive, and
   the PDF body does not duplicate recipient address lines.
