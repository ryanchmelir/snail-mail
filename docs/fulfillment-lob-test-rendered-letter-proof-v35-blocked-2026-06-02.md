# Fulfillment Lob Test-Mode Rendered Letter Proof v35 Blocked - 2026-06-02

Status: blocked before queue apply. No fulfillment submission was created, no
Lob request was attempted, and no Lob-rendered PDF was downloaded.

This record preserves the staging attempt to use the Web Checkout handed-off
paid order for the next Lob test-mode rendered-letter proof. It intentionally
omits full addresses, letter body text, checkout URLs, provider secrets, raw
provider IDs, provider URLs, invite codes, database URLs, and PDF bytes.

## Target

```text
Fly app: snailmail-staging
Observed Fly release version: v35
Observed API/SSHD state: started, checks passing
Health: /healthz ok
Mail order under review: order_5d35ae2da83cacefe5ddbf02ba920612
Source handoff: docs/staging-checkout-pdf-preview-proof-v34-2026-06-02.md
```

The order was the explicit paid order handed off by Web Checkout. It was not
queued or submitted by this fulfillment proof attempt.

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
`SNAILMAIL_FULFILLMENT_PROVIDER=lob` for the one-order dry-run path only.
`SNAILMAIL_FULFILLMENT_ENABLED=false`,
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
      --order-id order_5d35ae2da83cacefe5ddbf02ba920612"'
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
rendered_artifact_hash: sha256:55ad0f2da83a217b0bb4767eeb14c33f2951b14a603c704f06fa9221629056a0
rendered_artifact_page_count: 1
rendered_artifact_byte_count: 658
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

The detail command confirmed the order/payment/validation prerequisites and
confirmed that no fulfillment submission existed. It also showed the persisted
artifact was one page, so this order could not prove the acceptance item that
page 2+ does not inherit the first-page Lob reserve.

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
      --order-id order_5d35ae2da83cacefe5ddbf02ba920612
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
rendered_artifact_hash: sha256:55ad0f2da83a217b0bb4767eeb14c33f2951b14a603c704f06fa9221629056a0
rendered_artifact_page_count: 1
rendered_artifact_byte_count: 658
recipient_validation_id_present: true
return_validation_required: true
created: false
fulfillment_submission_id: -
fulfillment_provider_submission_id_present: false
ready_to_queue_lob_test_submission: false
ready_for_lob_test_paid_preflight: false
queue_issue_count: 1
queue_issue: artifact_letter_render_mismatch
operator_note: not safe to queue; resolve issues before creating a fulfillment submission
```

The queue boundary recomputed the letter artifact against the deployed renderer
and refused to queue because the stored paid artifact no longer matched the
current render output. This is the correct fail-closed behavior for a production
mailpiece proof.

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

Web Checkout needs to hand off a fresh paid order created after the current
staging deployment and current renderer, with body content long enough to
produce at least two pages. Fulfillment should then rerun the same explicit
one-order path:

1. `payments orders detail --order-id <fresh-order-id>`
2. `fulfillment queue paid-order --order-id <fresh-order-id> --dry-run`
3. Queue exactly one Lob test-mode submission only if the dry-run has zero
   issues.
4. Submit only that explicit submission with `submit-lob-test`.
5. Download/inspect the Lob-rendered test PDF and verify:
   `address_placement=top_first_page`, request-level `to` and `from`, no body
   covered by the Lob address/window/barcode band, page 2+ starts at normal
   margins, the small `stamps.sh` footer mark is present and unobtrusive, and
   the PDF body does not duplicate recipient address lines.

Operator note: the read-only order detail command currently reports general
queue readiness before a fulfillment submission exists, but the queue dry-run is
the decisive command for renderer-integrity comparison because it performs the
`artifact_letter_render_mismatch` check.
