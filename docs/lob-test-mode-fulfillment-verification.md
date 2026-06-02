# Lob Test-Mode Fulfillment Verification

This runbook verifies that the Lob adapter can create a test-mode letter with
the same request shape used by fulfillment, without using queued user letters or
enabling live mail.

## Safety Rules

- Fake fulfillment remains the default provider for local development.
- The command requires `--confirm-lob-test-mode`.
- `LOB_API_KEY` must be a Lob test key beginning with `test_`.
- Live keys beginning with `live_` are rejected even when
  `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`.
- The command forces live sends off for this verification path.
- The command does not open storage, claim worker rows, touch the TUI, or submit
  any user letter.
- The letter content, recipient, and metadata are synthetic verification data.

## Command

Configure only test-mode Lob credentials and a return address:

```bash
set -a
source .env.local
set +a

export LOB_API_KEY=test_...
export SNAILMAIL_RETURN_NAME="Snail Mail"
export SNAILMAIL_RETURN_ADDRESS=$'1 Return Way\nNew York, NY 10001'
```

Run the verification:

```bash
go run ./cmd/snailmail-admin fulfillment lob verify-test-submit \
  --confirm-lob-test-mode \
  --idempotency-key "lob-test-$(date -u +%Y%m%dT%H%M%SZ)"
```

`--idempotency-key` is optional. Supplying one makes an operator's repeated run
easier to correlate in Lob. `--timeout-seconds` defaults to `15`.

Expected output shape:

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
idempotency_key: lob-test-...
artifact_hash: sha256:...
page_count: 1
verified_at: 2026-05-29T00:00:00Z
operator_note: Lob test-mode submission returned a known status; no live mail was authorized by this command
```

Known raw statuses for this verification path are currently:

- `rendered` -> `accepted`
- `processed` -> `submitted`
- `failed` -> `failed`

## Operator Run

On 2026-05-30, the verification command was run from the fulfillment worktree
against Lob's real test-mode API with a `test_...` key sourced from the local
operator environment. The command supplied a synthetic return address and left
`SNAILMAIL_FULFILLMENT_LIVE_SENDS` unset.

Command shape:

```bash
go run ./cmd/snailmail-admin fulfillment lob verify-test-submit \
  --confirm-lob-test-mode \
  --idempotency-key "lob-test-operator-20260530T032826Z" \
  --timeout-seconds 20
```

Observed output, with the Lob letter id redacted:

```text
lob_test_submission_verified=true
provider: lob
key_mode: test
live_sends_allowed: false
response_shape_valid: true
provider_submission_id: ltr_...c7f
mailpiece_renderer: deterministic_app_pdf
address_placement: top_first_page
raw_status: processed
status: submitted
idempotency_key: lob-test-operator-20260530T032826Z
artifact_hash: sha256:6c7f4f8f1c6c28ab1024b08b58f8e03132e0f6daadc865ef85bc0c4c45e4e348
page_count: 1
verified_at: 2026-05-30T03:28:27Z
operator_note: Lob test-mode submission returned a known status; no live mail was authorized by this command
```

Result: the real Lob test-mode endpoint accepted the synthetic submission,
returned a non-empty letter id, and returned raw status `processed`, which is in
the explicit verification allowlist.

## What It Validates

The verification path builds a synthetic rendered PDF and submits through the
existing `LobFulfillmentProvider.SubmitLetter` adapter. The request includes:

- `POST /v1/letters`
- Basic Auth using the Lob test key
- `Idempotency-Key`
- parsed `to[...]` and `from[...]` address fields
- `address_placement=top_first_page`
- a `letter.pdf` multipart upload
- fulfillment metadata for letter, user, rendered artifact, and artifact hash

The synthetic verification request supplies both `FromName` and `FromAddress`
on the fulfillment request. Runtime-configured return address remains a safety
fallback for malformed requests, not the normal launch behavior.

The response is accepted only when Lob returns a non-empty letter id and a raw
status in the explicit verification allowlist. Unknown raw statuses fail the
command instead of being treated as `submitted` by the normal fulfillment
fallback mapping.

## Rendered Proof Acceptance

For the launch mailpiece proof, use the redacted Lob test-mode letter id from
the command output to inspect Lob's rendered preview or downloaded PDF in the
operator environment. Do not copy full addresses, letter body text, checkout
URLs, or provider secrets into shared notes.

Record only:

- target commit and command idempotency key;
- redacted provider id;
- `mailpiece_renderer: deterministic_app_pdf`;
- `address_placement: top_first_page`;
- raw Lob status and page count;
- whether the top address/window/barcode area is clear of body content;
- whether the PDF body avoids duplicated recipient address lines;
- whether typography and pagination are visually acceptable at printed scale.

## Troubleshooting

- `live fulfillment sends disabled`: a live key or live-send-enabled provider
  reached the verification boundary. Use a `test_...` Lob key.
- `fulfillment configuration invalid`: check `LOB_API_KEY`,
  `SNAILMAIL_RETURN_NAME`, and `SNAILMAIL_RETURN_ADDRESS`.
- `lob api error (...)`: inspect the Lob test-mode response and rerun with a
  fresh idempotency key if the previous request was malformed.
- `unknown Lob test submit status`: the adapter reached Lob, but the response
  status is not in the explicit verification allowlist. Treat this as an
  integration review item before trusting the submit path.

This command is a test-mode provider smoke path. Production readiness still
requires worker monitoring, routed alerts, and manual reconciliation runbooks
for `submission_unknown` and `retry_exhausted`.
