# Fulfillment Live-Send Readiness Checklist

This checklist prepares the path to controlled live Lob fulfillment without
authorizing live sends yet. It is a gate document, not an approval. Live mail
must remain blocked until every hard gate is complete and principal/product
approval is recorded.

## Current Status

As of 2026-06-01, live sends are not approved. The recipient-canonicalization
readiness audit is recorded in
`docs/fulfillment-live-send-readiness-audit-2026-05-30.md` against `main` at
`41801ad`; this checklist is the current gate state after return-address UX
landed. The exact-command preflight runbook for the current integrated baseline
is `docs/fulfillment-live-send-preflight-runbook-2026-05-30.md`. The
historical fake-provider paid-letter plan is
`docs/fulfillment-fake-provider-paid-letter-preflight-plan-2026-05-30.md`; the
current Lob test-mode paid-order preflight runbook is
`docs/fulfillment-lob-test-paid-order-preflight-runbook-2026-05-31.md`.

Recipient validation and correction canonicalization is now satisfied for the
recipient side of live-send readiness: approved normalized recipient addresses
become the preview/render/payment/fulfillment input, and fulfillment rechecks
the exact stored recipient validation ID before provider submission.

Known blockers:

- Lob test-mode fulfillment verification has passed against Lob's real test
  API, but test mode proves request shape only.
- Address validation foundation, Lob verification, app-layer gates, recipient
  TUI correction/approval, approved recipient correction canonicalization, and
  return-address account validation UX exist. Validation usage observability is
  now available through `snailmail-admin address validations usage`; the
  live-send operator run still needs final verification on the exact release
  commit.
- Staging routed alert delivery is smoke-verified through the integrated
  Platform path. The evidence is recorded in
  `docs/fulfillment-staging-alert-routing-smoke-2026-05-30.md`.
- Staging paid-state through Stripe webhooks is proven in
  `docs/staging-stripe-checkout-webhook-proof-success-2026-05-30.md`; this is
  now a prerequisite for Lob test-mode paid-order fulfillment preflight, not a
  live-send approval.
- Historical fake-provider paid-letter preflight discovery was attempted on
  2026-05-31 and stopped before queue inspection because Fly staging did not
  yet include `snailmail-admin payments orders detail`. See
  `docs/fulfillment-fake-provider-paid-letter-preflight-discovery-2026-05-31.md`.
- The historical rerun against staging v10 confirmed the admin command is
  available and order/attempt rows are consistent, then stopped because no
  pending fake fulfillment submissions exist. See
  `docs/fulfillment-fake-provider-paid-letter-preflight-discovery-rerun-2026-05-31.md`.
- The operator-safe queue boundary now targets one explicit paid, validated
  order and can create one pending Lob test-mode fulfillment submission while
  fulfillment, live sends, and worker loop remain disabled.
- Lob test-mode paid-order preflight was first attempted for staging order
  `order_de63af5c7f76bd89b0ff7821bccf143e`; queueing succeeded, but explicit
  Lob test submission failed with `invalid argument` before a provider id was
  stored, and Lob metadata inspection found no matching letter. See
  `docs/fulfillment-lob-test-paid-order-preflight-record-2026-05-31.md`.
- Lob test-mode paid-order submit was rerun after the diagnostic fix deployed
  to staging release `v19`; the explicit submit succeeded for the existing
  submission, provider inspection found a dashboard-visible Lob test-mode
  letter, and live sends remained disabled. See
  `docs/fulfillment-lob-test-paid-order-submit-rerun-2026-06-01.md`.
- Live-send safety hardening is recorded in
  `docs/fulfillment-live-send-safety-hardening-2026-06-01.md`: duplicate
  worker lease behavior, retry scheduling, queue idempotency, nonterminal
  `submission_unknown`, and production Lob webhook/inspection posture are
  mapped to executable tests and runbooks.
- Exact-release staging safety/admin preflight evidence for integrated commit
  `f706dc8` on Fly release `v25` is recorded in
  `docs/fulfillment-live-send-preflight-f706dc8-v25-2026-06-01.md`: local
  quality checks passed at the exact commit, Lob test-mode verification passed,
  routed alert smoke passed, admin list/detail/inspect-provider commands ran,
  and live sends remained disabled.
- Remaining blockers are production Lob account/webhook/secret review,
  production webhook smoke, central log retention posture, owner-controlled
  physical proof, and explicit principal/product approval for real physical
  mail.
- The owner-controlled physical proof runbook is prepared in
  `docs/fulfillment-owner-controlled-physical-proof-runbook-2026-06-02.md`,
  but it must not be executed until the current preview route is proven in
  staging and explicit approval authorizes one real physical letter.
- Principal/product approval for live mail has not been granted.

## Non-Negotiable Gates

Do not set `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` until all gates below are
checked off.

### Principal And Product Approval

- [ ] Principal engineer signs off on the exact code commit.
- [ ] Product signs off on the exact pilot scope, copy/content policy, and
  acceptable recipient list.
- [ ] Approval record includes date, approver names, commit hash, environment,
  pilot size, and rollback/stop owner.
- [ ] Approval explicitly states that real physical mail may be submitted.
- [ ] The first live-send window is scheduled with an operator present.

### Address Validation And Correction

- [x] Lob Address Verification adapter is implemented behind
  `internal/address`, not inside the TUI or fulfillment adapter.
- [x] Unknown provider statuses and provider failures fail closed as
  `provider_unavailable`.
- [x] Recipient address validation is required before payment.
- [x] Return address validation is required before fulfillment.
- [x] Corrected or ambiguous addresses require explicit user/operator approval
  of the normalized address.
- [x] The approved recipient validation snapshot ID is persisted on the
  order/letter boundary used by fulfillment.
- [x] Fulfillment refuses to submit when recipient or configured return
  validation is missing, stale, unapproved, undeliverable, or
  provider-unavailable.
- [x] Tests prove fulfillment cannot submit with missing/stale validation
  snapshots or canonical address mismatches.
- [x] A first-class return-address account model persists the approved return
  validation ID instead of matching only against configured return-address
  input at submit time.
- [x] Real Lob Address Verification calls happen only on explicit
  user/operator validation actions; autosave, reconnect, preview rendering,
  checkout, account display, fulfillment, and polling reuse snapshots only.
- [x] Saved recipients reuse approved matching validation metadata without
  provider calls and show checked/needs-check state honestly.
- [x] Validation request counts and outcomes are observable before public launch,
  without logging full addresses.
- [x] Address validation cost/reuse readiness audit is recorded in
  `docs/address-validation-cost-reuse-readiness-audit-2026-05-30.md`.
- [x] Address autocomplete is either explicitly out of scope or separately
  approved with pricing/rate-limit awareness.

### Payment And Artifact Integrity

- [x] Staging paid-state through Stripe webhooks is proven as a prerequisite for
  fulfillment preflight.
- [x] The submitted PDF artifact is exactly the artifact approved before
  payment.
- [x] The payment attempt/order selected for fulfillment is paid and not
  superseded, failed, canceled, or expired.
- [x] Retry checkout flows cannot accidentally create multiple active
  fulfillment submissions for the same letter.
- [x] Operator detail output can show the paid order/payment attempt and
  rendered artifact used for the fulfillment submission.
- [x] Operator-safe queue boundary exists to create exactly one pending
  Lob test-mode fulfillment submission from one explicit paid, validated order.
- [x] Exactly one paid staging order is queued through the approved app-layer
  fulfillment boundary as a pending Lob test-mode submission.
- [x] Exact-release Lob test-mode paid-order preflight is executed after the
  target paid order, rendered artifact, and fulfillment submission are tied
  together by read-only admin evidence.

### Fulfillment Worker Safety

- [x] Fake provider remains the default.
- [x] `SNAILMAIL_FULFILLMENT_ENABLED=false` remains the safe default.
- [x] `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false` remains the safe default.
- [x] Lob live keys are still rejected unless the live-send guard is explicitly
  true.
- [x] Provider submit config validation runs before worker claims.
- [x] Multiple workers cannot claim and submit the same pending submission.
- [x] `submission_unknown` remains provider-reconciliation-first and is not
  auto-retried.
- [x] `retry_exhausted` remains nonterminal and operator-reviewed.
- [ ] First live send uses one-shot worker mode with batch size `1`; no
  always-on loop for the first live submission.

### Lob Production Account And Webhooks

- [ ] Lob production account, billing, postage, and mail-use settings are
  reviewed.
- [x] Lob Address Verification pricing and expected launch usage are reviewed
  alongside print/mail pricing.
- [ ] Production API key is stored only in the deployment secret manager.
- [ ] Test and live Lob keys are clearly separated in deployment config.
- [ ] Lob webhook endpoint is reachable from Lob and signature verification is
  configured with the production webhook secret.
- [ ] Webhook duplicate handling and unsupported-event handling are verified in
  the target environment.
- [ ] Return address used for the pilot matches the approved account return
  address shown in stamps.sh.

### Observability And Alerting

- [ ] Worker logs are centrally collected with retention.
- [x] Routed webhook alert delivery is configured and smoke-verified in Fly
  staging through `snailmail-admin fulfillment alerts webhook-smoke`, with
  fulfillment disabled, live sends disabled, and worker loop disabled.
- [x] Fly staging has `SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook`,
  `SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL`, and any required webhook token set
  and smoke-verified with fulfillment disabled and live sends disabled.
- [x] Exact-release preflight reruns routed alert smoke before any worker or
  live-send command.
- [x] Operator can list/detail/inspect provider state for pending, unknown,
  exhausted, and failed submissions.
- [ ] On-call/owner knows the recovery commands and stop conditions.

### Privacy And Audit

- [ ] Logs and alert records do not include full addresses or letter bodies.
- [ ] Provider payloads stored locally are redacted.
- [ ] Operator run notes redact provider IDs when shared outside the operator
  environment.
- [ ] The audit trail can answer who approved the address, who approved live
  sending, which artifact was sent, and which provider id was returned.

## Final Preflight

Run these before requesting final live-send approval:

- [x] `git diff --check`
- [x] `go test ./...`
- [x] `go vet ./...`
- [x] Lob test-mode fulfillment verification succeeds on the exact commit.
- [ ] Address validation tests and smoke checks pass on the exact commit.
- [x] Lob test-mode paid-order queue and explicit `submit-lob-test` preflight
  is green for one safe staging target row.
- [x] Admin list/detail/inspect-provider commands are verified in the target
  environment.

### Lob Letter Rendering And Mailpiece Quality

Use `docs/lob-letter-rendering-contract.md` as the source of truth for this
gate. This is a launch blocker because the physical received letter is the
product.

- [x] The launch mailpiece renderer is versioned in the repository, not hand
  edited in the Lob Dashboard.
- [x] The chosen launch path is explicit: deterministic app-generated PDF, or
  Lob API-created template with `template_id` and `merge_variables`.
- [x] Lob templates are not used for the production launch path;
  Dashboard-authored templates are not accepted as the production source of
  truth.
- [x] Letter API requests send `address_placement=top_first_page` explicitly, or
  an owner-approved alternative is documented with pricing impact.
- [x] First-page body content starts below the Lob address/window/barcode
  reserve and is not covered by Lob's address block.
- [x] The PDF body does not duplicate recipient address lines that Lob already
  prints in the envelope-window address block.
- [x] Typography, margins, wrapping, pagination, and blank/long-letter behavior
  have automated render tests.
- [x] Lob test-mode rendered proof is visually inspected and accepted. Evidence
  is recorded in `docs/lob-letter-rendered-proof-2026-06-02.md`.
- [x] Owner-controlled physical proof runbook is prepared, with live execution
  sealed behind preview-route proof, production Lob posture, central logs, and
  explicit approval.
- [ ] One owner-approved physical live proof is received and inspected before
  public live send.

Use `docs/fulfillment-live-send-preflight-runbook-2026-05-30.md` for the exact
operator commands, stop conditions, and rollback posture. Passing that runbook
does not approve live sending by itself.

## First Live-Send Plan

This section is intentionally a template. Do not execute it until all gates and
approvals are complete.

Pilot constraints:

- One known consenting recipient.
- One approved return address.
- One paid order/letter.
- One rendered artifact.
- One worker pass.
- One operator watching logs and Lob dashboard/API state.

Execution posture:

- Set live-send secrets only in the target operator/deployment environment.
- Use `SNAILMAIL_FULFILLMENT_WORKER_LIMIT=1`.
- Use one-shot `cmd/snailmail-worker`; do not enable loop mode.
- Stop immediately if the worker returns `submission_unknown`, provider errors,
  retry scheduling, unexpected status, duplicate provider id, or missing
  webhook delivery.

Post-send checks:

- Record local submission id, redacted provider id, provider status, and
  webhook/event timeline.
- Verify no second active submission exists for the letter.
- Verify no queued rows were claimed unexpectedly.
- Keep live loop mode disabled until the first live send is reviewed.

## Approval Record Template

```text
Live-send approval status: NOT APPROVED
Date:
Commit:
Environment:
Pilot size:
Principal approver:
Product approver:
Operator:
Address validation gate complete: yes/no
Routed alerting complete or exception approved: yes/no
Live-send window:
Rollback/stop owner:
Notes:
```
