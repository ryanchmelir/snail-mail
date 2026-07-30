# Changelog

## 2026-07-30

### Added

- Added `snailmail-admin payments orders attach-return-profile-snapshot`, a
  support-confirmed recovery command for historical paid orders that are missing
  the order-level return-address snapshot. The command dry-runs by default,
  verifies the current approved sender profile for the same order user, refuses
  existing fulfillment submissions, avoids printing address/body/provider
  details, and requires `--apply --confirm-current-sender-profile-snapshot` to
  write the missing snapshot.

## 2026-06-04

### Changed

- Updated the Lob carrier-page renderer to use a centered black cover block:
  `A letter for {recipient} from {sender}` plus
  `Sent {Month Day, Year} via stamps.sh`, preserving user-entered name casing
  and removing the old corner/footer watermark from the mailpiece.
- Implemented the Lob basic Letter carrier-page renderer: generated PDF
  mailpieces now use page 1 as a clean carrier page, start customer-written
  content on page 2, keep recipient/return address lines out of the PDF body,
  and continue sending `address_placement=top_first_page`.
- Split page-count semantics for rendered artifacts. `RenderedArtifact.PageCount`
  is now the Lob/mailpiece PDF page count, while
  `RenderedArtifact.WrittenPageCount` drives customer quote, Stripe Checkout
  page description/metadata, `MailOrder.PageCount`, and
  `PaymentIntent.PageCount`, so a one-page written letter still prices at
  `$2.99` while Lob receives a two-page mailpiece artifact.
- Updated fulfillment/admin guardrails and support-safe output to validate the
  exact mailpiece artifact hash/page count while showing redacted
  `customer_letter_page_count`, `rendered_artifact_written_page_count`, and
  `mailpiece_pdf_page_count` evidence for operators.

## 2026-06-03

### Added

- Added `docs/future-mail-product-direction-prd.md`, recording the accepted
  future mail catalog direction, vendor landscape, and the immediate Lob
  carrier-page basic Letter slice: keep `top_first_page`, make page 1 a clean
  mailing carrier, start the customer-written letter on page 2, preserve
  customer-facing page count/pricing, and keep `stamps.sh` footer branding on
  the carrier page only.
- Added the production browser/Stripe icon asset set under `internal/web/assets`
  plus public routes for `/favicon.ico`, `/favicon.svg`,
  `/apple-touch-icon.png`, `/icon-192.png`, `/icon-512.png`,
  `/site.webmanifest`, and `/brand/stamps-stripe-icon.png`. Public pages and
  checkout return pages now advertise the favicon/manifest tags, and the
  production plan records the Stripe Dashboard branding upload path.
- Added `snailmail-admin support outcomes record-refund`,
  `record-cancellation`, and `record-manual-review` plus
  `docs/support-operational-outcome-recording.md`, giving support dry-run-first
  redacted outcome recording by `mail_...`, order id, or fulfillment submission
  id. Writes require `--apply --confirm-record-outcome`, append idempotent
  `support_outcome` mail events only, and avoid printing full addresses, letter
  bodies, checkout URLs, raw Stripe IDs, raw Lob/provider IDs, provider URLs, or
  secrets.
- Added `docs/production-live-send-runtime-deploy-2026-06-03.md`, preserving
  redacted Fly production release evidence for the invite-gated live Lob
  runtime deploy with Stripe still in test mode.
- Added a staging-safe Lob test-mode worker path:
  `SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED=true` lets
  `cmd/snailmail-worker` process already-pending Lob submissions with a
  `test_...` key while `SNAILMAIL_FULFILLMENT_ENABLED=false`, live sends false,
  and worker loop false. Worker claims are now scoped to the configured
  fulfillment provider, with tests proving Lob test-mode worker submission and
  fake/Lob pending-row isolation. Added
  `docs/fulfillment-lob-test-worker-auto-submit-staging-readiness-2026-06-03.md`
  with the redacted staging readiness check and remaining proof blockers:
  integrated deploy plus a fresh approved paid Web Checkout order.
- Added
  `docs/fulfillment-lob-test-rendered-letter-proof-v37-2026-06-03.md`,
  preserving the accepted staging v37 Lob test-mode rendered-letter proof for
  the explicit 3-page Web Checkout order
  `order_85e4abf882c932de7f262497413411d5`: one Lob submission was queued and
  submitted, `address_placement=top_first_page` was confirmed, Lob raw status
  `rendered` mapped to accepted provider inspection status, the downloaded
  Lob-rendered PDF passed first-page reserve, page 2+ margin, footer mark,
  request `to`/`from`, and no duplicated recipient-address checks, while live
  sends and worker loop remained disabled.
- Added `docs/address-postgres-regression-evidence-2026-06-03.md` with
  current-main Address regression evidence against the scratch Postgres target:
  full Postgres store contract, structured address persistence, canonical
  selected-address reuse, saved-recipient reuse with zero duplicate provider
  calls, support-summary redaction, and admin/support output leak checks.

### Changed

- Production Fly config now uses the owner-approved invite-gated live-mail
  posture: `order_attempt` payment read model, Lob address validation, Lob
  fulfillment provider, fulfillment enabled, live sends enabled, and a
  production worker loop. Stripe remains controlled by secrets and is expected
  to stay in test mode for the owner proof.
- Regenerated favicon, app icons, and Stripe icon assets from the updated
  `internal/web/assets/favicon.svg`, and recorded the redacted production
  invite-secret repair for the owner proof.
- Fixed the staging Lob worker submit path so `FulfillmentWorker` uses stored
  approved address-validation evidence, passes the account return
  `MailingAddress()` into fulfillment, and accepts common one-line
  comma-separated US addresses in the temporary Lob parser without weakening
  incomplete-address rejection. Added
  `docs/fulfillment-staging-worker-auto-submit-proof-2026-06-03.md` with
  redacted Fly staging `v41` evidence: one fresh pending Lob submission was
  auto-claimed by the worker, submitted once to Lob test mode, inspected as raw
  `rendered`/mapped `accepted`, and followed by an empty pending/problem queue.
- Stripe payment webhook ingestion now queues one pending fulfillment submission
  through `FulfillmentService.QueuePaidOrder` after paid order/attempt
  convergence. Duplicate and follow-up paid webhook deliveries reuse the same
  active fulfillment submission, while live sends and worker-loop settings
  remain controlled by the existing fulfillment configuration.

## 2026-06-02

### Added

- Added
  `docs/fulfillment-lob-test-rendered-letter-proof-v35-one-page-blocked-2026-06-02.md`
  to preserve the staging v35 follow-up for the explicit Web Checkout order
  `order_3cf3bf67da3e39d3383e579d5c93ad96`: paid/validation evidence was
  present and queue dry-run had zero issues, but Fulfillment stopped before
  queue apply because the rendered artifact was one page and could not prove
  page 2+ Lob margin behavior.
- Added
  `docs/fulfillment-lob-test-rendered-letter-proof-v35-blocked-2026-06-02.md`
  to preserve the staging v35 Lob rendered-letter proof attempt: the explicit
  Web Checkout order remained unqueued, queue dry-run refused with
  `artifact_letter_render_mismatch`, the artifact was only one page, and no Lob
  request or live-send behavior was attempted.
- Added
  `docs/fulfillment-owner-controlled-physical-proof-runbook-2026-06-02.md`
  for the future one-letter owner-controlled physical proof using the accepted
  deterministic PDF renderer and `address_placement=top_first_page`. The
  runbook is prepared only; live execution remains sealed behind preview-route
  staging proof, production Lob/webhook/secret posture, central log retention,
  and explicit principal/product approval.
- Recorded the Lob test-mode rendered proof for the repo-owned deterministic
  PDF mailpiece in `docs/lob-letter-rendered-proof-2026-06-02.md`: staging
  used a Lob `test_...` key, `address_placement=top_first_page`, request-path
  sender/return data, a downloaded Lob-rendered PDF, and redacted visual
  acceptance evidence while live sends and worker loop remained disabled.
- Added `docs/lob-letter-rendered-proof-2026-06-02.md` with the production
  mailpiece rendering implementation evidence, exact Lob test-mode proof
  command, visual acceptance checklist, and the local credential blocker for
  running the real Lob proof from this worktree.
- Added `snailmail-admin payments orders support-lookup` and
  `docs/support-mail-reference-lookup.md` so support can start from a
  customer-visible `mail_...` reference, optional receipt email, and
  approximate time, then receive a redacted order/payment/artifact/address
  validation/fulfillment view without manual database access.
- Added
  `docs/address-canonical-normalization-v34-staging-proof-2026-06-02.md`,
  preserving the focused Fly staging v34 proof for the canonical-address
  normalization fix: structured Lob test-mode recipient/return validation,
  exact usage deltas, zero duplicate reuse snapshots, redacted support-summary
  output, and focused app/TUI checkout tests for the no-comma canonical
  address path.
- Added support lookup tests for paid, unpaid, expired, submitted, mailed,
  missing-reference, ambiguous-reference, receipt-filter disambiguation, and
  no-result cases, including assertions that letter bodies, full addresses,
  checkout URLs, and raw provider IDs are not printed.
- Added `docs/staging-support-mail-reference-lookup-proof-2026-06-02.md` with
  Fly staging release `v29` evidence for
  `snailmail-admin payments orders support-lookup`: found lookup by
  customer-visible `mail_...`, approximate-time filtering, receipt-filtered
  no-result behavior, plain no-result behavior, payment/latest-attempt state,
  fulfillment state, address support summaries, and next-action flags.
- Added `docs/fulfillment-support-cancel-staging-acceptance-2026-06-02.md`
  with Fly staging release `v29` acceptance evidence for
  `snailmail-admin fulfillment submissions cancel-before-submission`: command
  discovery, dry-run default behavior, unsafe submitted/provider row refusal,
  post-check unchanged state, support-safe output, and no cancellation applied.
- Added a first-party exact PDF preview surface at `/pay/{token}/preview` plus
  `docs/first-party-pdf-preview-surface.md`. The route reuses the short-lived
  checkout token, serves the exact persisted PDF artifact bytes tied to the
  payment intent, and sets `Cache-Control: no-store` and no-index headers.
- Added `docs/staging-pdf-preview-proof-blocked-2026-06-02.md`: Fly staging
  release `v30` still returned a plain 404 for `/pay/{token}/preview`, while
  `/pay/{token}` remained deployed, so the preview acceptance proof is blocked
  until staging includes the preview-route commit.

### Changed

- Added the first-party `/pay/{token}/preview` URL to Stripe Checkout
  `custom_text.submit.message` as `Letter Preview: [open preview](...)` so the
  preview affordance lives in hosted Checkout, and removed the duplicate TUI
  preview link plus
  mailing-window hint from the TUI payment screen.
- Added `docs/stripe-checkout-preview-link-proof-plan-2026-06-02.md` for the
  post-deploy proof that the user can review order facts in the TUI, open
  Stripe Checkout, open the Letter Preview link in a new tab, return to
  Checkout, pay, and still converge first-party payment state.
- Added `docs/staging-stripe-checkout-preview-link-proof-blocked-2026-06-02.md`
  noting that staging was still on release `v36`, so the `Letter Preview`
  proof must wait for a deployment of the copy-fix commit.

## 2026-06-01

### Added

- Added an app-level redacted address-validation support summary for recipient
  and return-address state, plus `payments orders detail` output using safe
  labels, provider name/mode, and evidence category without printing entered or
  normalized address lines.
- Added
  `docs/address-validation-support-summary-staging-proof-2026-06-02.md`,
  recording Fly staging release `v29` proof that redacted order detail summaries
  show safe recipient/return-address labels without full address lines.
- Added `domain.StructuredAddress` and
  `docs/address-structured-contract.md` so USPS/Lob address validation can use
  structured street/city/state/postal/country fields as the primary app/domain
  contract while preserving line-oriented mailing addresses for rendering,
  fingerprints, audit, and legacy records.
- Added migration `0022_structured_address_fields.sql` to persist structured
  address fields for contacts and account return addresses alongside the
  existing line JSON.
- Added `snailmail-admin address validations structured-lob-proof` and
  `docs/structured-lob-validation-production-readiness-proof-2026-06-01.md`
  to prove structured recipient/return-address validation against Lob test mode
  with redacted usage deltas and no duplicate saved-recipient/sender-profile
  reuse snapshots. Appended the fresh Fly staging release v25 pass output:
  exactly two Lob snapshots, one recipient and one return, with zero reuse
  duplicates.
- Added `docs/lob-us-verification-test-mode-contract.md` and the explicit
  `snailmail-admin address validations lob-test-fixtures` staging QA command to
  verify Lob US Verification test-mode fixtures without printing address lines.
- Added `docs/lob-us-verification-test-mode-staging-proof-2026-06-01.md` with
  real staging Lob test-mode evidence from release `v22`.
- Added `docs/production-checkout-readiness-2026-06-01.md`,
  `docs/staging-checkout-production-readiness-proof-2026-06-01.md`, and
  `docs/staging-checkout-production-readiness-proof-v25-2026-06-01.md` to
  preserve the production checkout readiness contract and earlier staging
  blocker evidence.
- Added
  `docs/staging-checkout-production-readiness-proof-v26-2026-06-01.md` plus
  screenshot evidence for the successful release v26 rerun: Apple Pay and Card
  were visible, Link/Klarna/Bank/Amazon Pay clutter was absent, Stripe test
  payment completed, `/pay` return pages stayed `no-store`, and limited/full
  parity reported zero mismatches.
- Added
  `docs/fulfillment-lob-test-paid-order-submit-rerun-2026-06-01.md`,
  preserving the staging release `v19` rerun for order
  `order_de63af5c7f76bd89b0ff7821bccf143e`: the existing pending Lob
  submission was explicitly submitted with a Lob test key, live sends remained
  disabled, provider inspection found a dashboard-visible Lob test-mode letter,
  and raw provider ids were redacted from shared evidence.
- Added `docs/fulfillment-live-send-safety-hardening-2026-06-01.md` to map
  duplicate-worker lease behavior, retry scheduling, Lob queue idempotency,
  `submission_unknown` provider reconciliation, and production Lob
  webhook/inspection posture to executable tests and preflight gates.
- Added
  `docs/fulfillment-live-send-preflight-f706dc8-v25-2026-06-01.md`,
  preserving the exact-release staging safety/admin preflight for integrated
  commit `f706dc8` on Fly release `v25`: live-send safety hardening was present,
  exact-commit checks passed, Lob test-mode verification passed, routed alert
  smoke delivered, admin list/detail/inspect-provider checks ran, and live
  sends remained disabled.
- Added `snailmail-admin fulfillment submissions cancel-before-submission` and
  `docs/fulfillment-support-cancel-before-submission.md` so support can dry-run
  and explicitly apply a pre-provider cancellation for one internal paid
  order/submission without DB edits, raw provider ids, worker loop changes, or
  live-send guard changes.

### Changed

- Changed the production mailpiece renderer to submit a body-only deterministic
  PDF: the first page reserves a 3.5-inch top band for Lob's address/window and
  barcode area, subsequent pages use normal margins, unsupported control
  characters are normalized, long content wraps/paginates deterministically,
  and recipient/return addresses are no longer duplicated in the PDF body.
- Changed Lob letter submission requests to send
  `address_placement=top_first_page` explicitly and added safe admin output
  fields for the deterministic app PDF renderer and address placement proof.
- Changed the Lob test verification request to supply both sender name and
  sender address from the fulfillment request, leaving configured return
  address as fallback rather than the normal launch path.
- Hardened the address validation decision contract so `auto_continue` selects
  the provider-normalized canonical mailing address, Lob/DPV evidence drives
  safe-standardization versus user-choice decisions, conservative structured
  component guardrails fail closed, and saved-recipient/profile enrichment uses
  an app-level update policy instead of TUI materiality heuristics.
- Updated the fulfillment live-send readiness checklist to mark the
  exact-release Lob test-mode paid-order preflight green while keeping live
  sends blocked on live-send preflight, production Lob review, central log
  retention posture, and explicit principal/product approval.
- Updated the fulfillment live-send readiness checklist to mark code-level
  worker safety gates as satisfied while leaving the first live-send one-shot
  pilot, production Lob review, exact-release preflight, and approval gates
  blocked.
- Updated the fulfillment live-send readiness checklist to mark the `f706dc8`
  staging exact-release preflight evidence satisfied while leaving production
  Lob review, central log retention, principal/product approval, and the
  one-shot live-send pilot blocked.
- Updated Lob address-verification test-mode handling so documented Lob test
  fixtures are sent using Lob's documented `primary_line` plus five-digit
  `zip_code` shape, can exercise deliverable/correction/undeliverable paths,
  and arbitrary real-looking addresses checked with a `test_...` key are
  treated as test-mode-unverifiable instead of real deliverability evidence.
- Updated the Lob US Verification adapter to send structured addresses directly
  as `primary_line`, optional `secondary_line`, `city`, `state`, and `zip_code`
  when structured input is present, leaving line parsing as a legacy/free-text
  fallback.
- Routed the structured TUI address fields through the app structured-address
  contract for recipient validation, return-address validation, saved
  recipients, and sender profiles, so the new UI does not fall back to
  multiline parsing as the primary path.
- Saved the visible Write sender receipt email into the sender profile during
  first-letter setup, while preserving the existing Account Settings behavior
  that profile receipt edits do not mutate an active draft receipt.
- Tightened launch copy in the TUI and Stripe/Lob provider descriptions to say
  `stamps.sh letter` and plain `letter` wording instead of internal
  USPS-compatibility/rendering language.
- Restricted hosted Stripe Checkout sessions to card payments for launch and
  disabled Link display per Checkout Session so Link-powered Bank/Klarna
  funding options do not crowd a single-letter checkout.
- Normalized legacy payment status reads for expired Checkout Sessions so a
  canceled legacy payment intent with an expired first-party checkout link is
  shown as an expired attempt, matching the order/attempt read model.
- Documented the remaining public-launch gaps, owner dashboard expectations,
  and team-by-team launch sprint plan in existing product/worktree context docs.
- Added checkout readiness guardrails covering card-only Stripe Session params,
  order-attempt-backed `/pay` state pages, and fulfillment queue idempotency
  when non-paid retry/reopen attempts exist beside a paid order.
- Added Launch Operations / Trust and Policy onboarding to the role handoff doc.

## 2026-05-31

### Added

- Added durable address-validation approval records and selected mailing-address
  fingerprints so app gates can distinguish validation evidence from the exact
  address approved for mail.
- Added app-level minimal-keystroke decision boundaries for recipient and
  return addresses, including auto-continue approval for provider-backed safe
  standardization and reuse of existing decisions without duplicate provider
  calls.
- Added saved-recipient and return-address reuse against approval evidence, plus
  lazy upgrade of legacy checked metadata without provider calls and
  checkout/fulfillment tests for provider-unavailable and selected-address
  mismatch gate states.
- Added provider-independent address validation evidence and decision
  classification for Lob responses, including DPV confirmation/footnote,
  inactive/vacant/risk, confidence, unknown-evidence, and fail-closed tests.
- Added `docs/address-validation-provider-evidence-decision-model.md` to define
  the provider-evidence-backed decision model for minimal-keystroke address
  validation, including safe standardization versus material correction,
  selected mailing-address storage, checkout/fulfillment gate implications, and
  duplicate-call test coverage.
- Added `docs/address-validation-minimal-keystroke-ux-redesign.md` to capture
  the product correction for address validation: `tab` should check/reuse
  validation and continue without extra keystrokes when no user decision is
  required, app services should own the decision contract, and Preview should
  not be the normal validation work surface.
- Added `docs/tui-address-validation-minimal-keystroke-plan.md` with the TUI
  behavior, keymap, footer, state-ownership, automated-test, and manual-QA plan
  for the minimal-keystroke address flow once Address exposes the required app
  decision model.
- Added `docs/lob-address-validation-staging-qa-2026-05-31.md` with the
  passing staging Lob test-mode address-validation QA evidence: runtime
  guardrails, baseline/post usage reports, explicit recipient and return checks
  creating exactly two new Lob snapshots, saved-recipient/return-address reuse
  creating zero repeat checks, and Lob test-mode limitations.
- Added `docs/lob-address-validation-staging-test-posture-2026-05-31.md` to
  prepare the Platform-owned staging switch from fake address validation to Lob
  test-mode validation, including runtime guardrails, usage evidence, manual QA
  for saved-recipient/return-address reuse, rollback, and Lob test-mode
  limitations.
- Added
  `docs/staging-stripe-checkout-webhook-proof-lob-success-2026-05-31.md`,
  preserving the fresh SSH/TUI Stripe Checkout proof on Lob-validation staging:
  Stripe hosted Checkout showed stamps.sh branding, the signed
  `checkout.session.completed` webhook converged app state to paid, `/pay`
  return pages stayed `no-store`, parity remained zero mismatch, and
  `order_de63af5c7f76bd89b0ff7821bccf143e` is approved for Fulfillment's Lob
  test-mode paid-order preflight.
- Added
  `docs/staging-stripe-checkout-webhook-proof-paid-order-2026-05-31.md`,
  preserving the fresh Fly staging SSH/TUI Stripe Checkout proof against
  release v16. Payment, webhook convergence, first-party return page
  `no-store`, post-paid `/pay` non-redirect behavior, and read-only parity
  passed; Fulfillment handoff stopped because the fresh paid order lacked an
  approved recipient validation snapshot.
- Prepared the reviewed staging payment read-model flip: Fly staging now has
  the narrow `SNAILMAIL_PAYMENT_READ_MODEL=order_attempt` config change ready
  for deployment, plus a staging flip runbook with exact deploy, verification,
  rollback, and stop-the-line commands.
- Added the read-only Web Checkout payment read shadow audit:
  `snailmail-admin payments order-attempts parity` compares legacy
  `payment_intents` reads with opt-in `MailOrder` / `PaymentAttempt` reads,
  reports mismatches without changing user-facing behavior, and includes a Fly
  staging evidence runbook.
- Added `FulfillmentService.QueuePaidOrder` and
  `snailmail-admin fulfillment queue paid-order` so an operator can dry-run or
  create exactly one pending Lob test-mode fulfillment submission from one
  explicit paid, validated order while fulfillment, live sends, and worker loop
  remain disabled.
- Added `snailmail-admin fulfillment submissions submit-lob-test` to submit
  one explicit pending Lob submission with a Lob `test_...` key, redacted
  provider evidence, and no worker queue claim.
- Added
  `docs/fulfillment-lob-test-paid-order-preflight-runbook-2026-05-31.md` with
  the exact staging-safe commands for Lob test-mode paid-order queueing,
  read-only payment/artifact/submission detail, explicit submission, redacted
  evidence, and stop/rollback posture.
- Added
  `docs/fulfillment-lob-test-paid-order-preflight-record-2026-05-31.md` to
  record the first staging run for order
  `order_de63af5c7f76bd89b0ff7821bccf143e`: the Lob queue boundary succeeded,
  the explicit submit returned `invalid argument`, and provider metadata
  inspection found no Lob letter.

### Fixed

- Fixed the Lob test-mode paid-order submit diagnostics so
  `snailmail-admin fulfillment submissions submit-lob-test` prints a redacted
  failure-phase report before returning nonzero, including whether the failure
  happened before a Lob request, in a Lob response, or in request transport.
- Fixed the temporary Lob fulfillment address conversion to accept approved
  canonical last lines in either `City, ST ZIP` or `City ST ZIP` form and to
  report recipient/return parse failures with actionable context instead of a
  bare `invalid argument`.
- Fixed `snailmail-admin payments orders detail --order-id` so it can inspect
  paid order/payment/artifact readiness before any fulfillment submission
  exists, reporting the expected `fulfillment_submission_missing` pre-queue
  issue without printing private content.
- Fixed Write sender setup at default 80x24 terminal size so the promoted
  return-address field and receipt field are visible without expanding the
  macOS terminal, restored muted example-style placeholders for address and
  letter fields, and made Preview explain the sender-profile requirement before
  routing `tab` back to setup.
- Wired the live SSH checkout service with the same
  `AddressValidationService` used by the TUI before installing the Stripe
  checkout coordinator, so a fresh approved recipient validation can be enforced
  and snapshotted onto checkout letters and dual-written mail orders.

## 2026-05-30

### Added

- Added the first opt-in order/attempt-backed payment status reader behind
  `SNAILMAIL_PAYMENT_READ_MODEL=order_attempt`, while keeping legacy
  `payment_intents` reads as the default. Parity tests now compare legacy and
  order/attempt readers for open, paid, failed, canceled, expired, retry, and
  superseded checkout states.
- Added `docs/payment-read-model-flip-plan-2026-05-30.md` to define the
  controlled Web Checkout payment read-model flip plan: staging proof evidence,
  remaining legacy `payment_intents` dependencies, target `MailOrder` /
  `PaymentAttempt` reads, affected surfaces, dry-run/apply gates, rollback,
  observability, and exact flip criteria.
- Added a redacted Fly staging Stripe checkout/webhook proof rerun report:
  public SSH, first-party `/pay` redirect, and Stripe test Checkout succeeded,
  but the proof stopped because the expected staging Stripe webhook endpoint is
  not configured in the Stripe account.
- Added the successful Fly staging Stripe checkout/webhook proof report after
  Platform configured the Stripe test-mode endpoint: a fresh SSH/TUI checkout
  paid through Stripe, signed webhook events were recorded, TUI state converged
  to paid, and `/pay` stopped redirecting after paid state.
- Added aggregate address-validation usage observability over durable snapshots,
  plus `app.AddressValidationUsageService` and
  `snailmail-admin address validations usage` for provider/purpose/outcome
  counts and operator-supplied Lob spend estimates without printing full
  addresses.
- Added saved-recipient validation reuse: contacts can store an approved
  validation ID, checked timestamp, and hashed canonical-address fingerprint;
  the TUI shows checked/needs-check states and reuses checked saved recipients
  without passive Lob calls.
- Added `docs/address-validation-cost-launch-posture.md` with the Lob AV unit
  cost source/date, `--lob-unit-cost-cents 5` launch command posture, pilot
  stop thresholds for excessive address checks, and the still-pending real
  Postgres contract follow-up.
- Added `docs/address-validation-cost-reuse-readiness-audit-2026-05-30.md` to
  audit saved-recipient validation reuse, return-address validation posture,
  provider-spending paths, cache/staleness rules, and the preconditions for
  switching address validation from fake to Lob.
- Added `docs/lob-address-validation-switch-runbook-2026-05-30.md` with the
  target-environment Lob address-validation switch checklist: exact config and
  secret names, Postgres contract requirement, usage/cost threshold checks,
  rollback to fake provider, and saved-recipient/return-address manual QA.
- Added `docs/lob-address-validation-target-evidence-2026-05-31.md` to define
  the target-environment evidence packet for a future Lob address-validation
  switch, including the safe real Postgres contract route and current pending
  status without switching providers.
- Added `docs/address-validation-usage-observability.md` with the operator
  command, cost controls, no-background-validation contract, and Lob test-mode
  deliverability caveat.
- Added `docs/staging-release-foundation.md` and
  `docs/staging-order-attempt-backfill-run-record-template.md` to define the
  minimum real staging target, environment requirements, backup/snapshot record,
  and safe Web Checkout order-attempt backfill dry-run path.
- Added `docs/fly-staging-provisioning.md`,
  `deploy/fly/staging/fly.toml`, and `deploy/fly/staging/Dockerfile` as the
  concrete Fly staging proposal with app names, process groups, Postgres
  attach/backup steps, secret names, and no-op verification commands.
- Added `docs/fly-staging-cost-note.md` as the pre-provisioning owner approval
  checkpoint for the proposed Fly staging footprint, expected baseline cost,
  immediate/deferred paid pieces, and rejected cheaper unmanaged Postgres
  context.
- Updated platform staging docs to mark Option A, full Fly, as the accepted
  architecture and to prepare the owner-run provisioning values for Fly org
  `stamps.sh`, app `snailmail-staging`, Managed Postgres cluster
  `snailmail-staging-pg`, backup capture, health checks, and Web Checkout
  dry-run handoff.
- Updated the Fly staging runbook to use the dedicated project org `stamps.sh`
  instead of a personal Fly org before provisioning paid resources.
- Added `docs/fly-staging-provisioning-run-2026-05-30.md` to record the actual
  Fly staging app, Managed Postgres cluster, release, backup ID, health checks,
  and Web Checkout dry-run handoff values without committing secrets.
- Added `docs/fulfillment-live-send-readiness-audit-2026-05-30.md` to document
  the fulfillment review of recipient canonicalization against `main` at
  `41801ad`.
- Added `docs/fulfillment-live-send-preflight-runbook-2026-05-30.md` with the
  exact operator commands for commit verification, Lob test-mode verification,
  isolated fake-provider one-shot worker startup, target admin inspection, and
  stop/rollback handling before any live-send pilot request.
- Added `docs/fulfillment-alert-routing-decision.md` to document the routed
  alert sink versus log-only pilot exception decision before live sends.
- Added an HTTPS webhook fulfillment alert sink behind `FulfillmentAlertSink`,
  with env wiring from `cmd/snailmail-worker`, additive structured log delivery,
  conservative alert payload redaction, and a smoke test for delivery plus
  redaction behavior.
- Added `docs/fulfillment-staging-alert-routing-smoke-2026-05-30.md` to record
  the first Fly staging alert-routing check and the exact missing webhook target
  env request.
- Updated the staging alert-routing record after Platform configured the
  integrated staging API webhook target and Fulfillment reran the smoke with
  fulfillment disabled, live sends disabled, and worker loop disabled.
- Added `docs/fulfillment-fake-provider-paid-letter-preflight-plan-2026-05-30.md`
  to define the exact-release staging plan for a fake-provider paid-letter
  fulfillment pass after Stripe webhook paid-state proof, including guard
  checks, existing admin inspection commands, the missing paid
  order/artifact-detail evidence, one-shot fake worker scope, and remaining
  Lob live-send blockers.
- Added `snailmail-admin payments orders detail`, a read-only operator command
  for fulfillment preflight that ties together one mail order, paid payment
  attempt, rendered artifact, payment intent, address-validation metadata, and
  fulfillment submission without printing addresses, letter bodies, checkout
  URLs, or raw provider ids.
- Added `docs/fulfillment-fake-provider-paid-letter-preflight-discovery-2026-05-31.md`
  to record the first staging preflight discovery attempt. It stopped before
  queue inspection because the deployed staging admin binary did not yet include
  `snailmail-admin payments orders detail`.
- Added `docs/fulfillment-fake-provider-paid-letter-preflight-discovery-rerun-2026-05-31.md`
  to record the staging rerun after the admin command deployed. The command was
  available and order/attempt rows were consistent, but discovery stopped
  because no pending fake fulfillment submission existed.

### Changed

- Updated the live-send readiness checklist to mark recipient and return
  address validation/canonicalization as satisfied while keeping live sends
  blocked on validation cost observability, exact-commit preflight, alert
  posture, and principal/product approval.
- Changed the live-send preflight runbook to require the operator/integration
  owner to supply the exact release commit under approval instead of using a
  fixed historical baseline SHA.
- Changed fulfillment alert routing docs from "sink not implemented" to
  "webhook sink implemented; target verification or explicit log-only exception
  still required."
- Updated recipient compose navigation so saved recipients are entered with
  explicit right-arrow focus, `tab` stays on manual fields, and focused picker
  copy uses `enter use recipient`.
- Promoted sender profile setup into `write / sender`, persisted optional
  receipt email with the saved return address, and shortened Write breadcrumbs
  so future steps no longer appear current.
- Split saved sender-profile receipt email from active draft receipt email so
  Account Settings cannot accidentally persist one-off draft receipt values.
- Quieted normal Write/customer copy so the welcome surface describes the
  current `letter` instead of exposing draft/autosave language, and local
  preview/review/payment footers no longer repeat the global quit shortcut.
- Simplified the visible Write keymap around `tab` for forward progression,
  `esc` for back, `enter` for activation/newlines, and `ctrl+s` for saving.
  Saved recipients now reuse approved address checks through the app read model
  and show checked state when the approved address still matches.
- Replaced the borrowed cyan TUI focus color with a restrained stamps.sh accent
  palette: active navigation, focused fields/cursors, selected rows, and the
  first-party payment link now use `#e5483e` on dark terminal surfaces and
  `#b7352d` on light/paper surfaces.

## 2026-05-29

### Added

- Added `docs/product-architecture-direction.md` with the product thesis,
  audience, UX principles, architecture direction, current gaps, and build
  slices.
- Added `docs/project-context.md` to capture current product decisions,
  principal defaults, deployment recommendation, data posture, and next slice.
- Added `docs/web-checkout-bridge-architecture.md` to define the first-party
  short checkout URL, web/API checkout bridge, token model, TUI contract, and
  future website growth path.
- Added `docs/lob-fulfillment-slice-plan.md` to define the fulfillment/Lob
  integration slice plan, provider boundary, worker path, webhook posture, and
  live-send safety requirements.
- Added `docs/agent-welcome-and-role-handoff.md` to define the Web Checkout
  Bridge Engineer and Fulfillment Platform Engineer roles, onboarding reading,
  assignments, and quality expectations.
- Added `docs/address-deliverability-slice-plan.md` and expanded the agent
  handoff for an Address & Deliverability Engineer role covering fake
  validation, Lob Address Verification, durable validation snapshots, and
  pre-payment/pre-fulfillment address gating.
- Added `docs/integration-review-2026-05-29.md` to capture the combined
  checkout-bridge/fulfillment review, follow-up critiques, and future
  workstream branch policy.
- Added `docs/worktree-operating-model.md` to define separate branch/worktree
  operating rules and immediate assignments for Web Checkout, Fulfillment, and
  TUI/UX workstreams.
- Added `docs/tui-ux-polish-backlog.md` to preserve deferred Account, footer,
  saved-recipient picker, internal-ID, and draft/autosave UX critique for the
  next larger TUI polish slice.
- Clarified `docs/worktree-operating-model.md` for the Address &
  Deliverability workstream, including branch prefix, worktree path,
  handoff `Commit` field, and the rule that downstream engineers do not develop
  directly in the principal integration worktree.
- Added `internal/domain` with postal address normalization, letter drafts, and
  validated lifecycle state transitions.
- Added user, SSH identity, draft, and mail event domain primitives.
- Added `internal/app` with a compose preview use case for turning raw TUI input
  into domain-backed preview data.
- Added `internal/app` identity and draft services for SSH key based user
  lookup and draft autosave.
- Added `internal/storage` with a persistence boundary for users, SSH
  identities, drafts, letters, and mail events.
- Added `internal/storage/memory` as a local/test implementation of the storage
  boundary.
- Added `migrations/0001_initial.sql` for the first durable Postgres schema.
- Added `internal/storage/postgres` as a `database/sql` Postgres implementation
  of `storage.Store`.
- Added configurable runtime storage with `SNAILMAIL_STORAGE`,
  `SNAILMAIL_DATABASE_URL`, and startup migrations.
- Added invite-code policy helpers and initial SSH invite gating for unknown
  keys.
- Added durable invite domain/storage support, `migrations/0002_invites.sql`,
  and one-time invite claiming during SSH identity creation.
- Added `.env.example`.
- Added reusable storage contract tests and wired them to the memory store.
- Added skipped-by-default Postgres storage contract tests enabled by
  `SNAILMAIL_TEST_DATABASE_URL`.
- Added `docker-compose.yml` and `docs/postgres-smoke-test.md` for local
  Postgres smoke testing.
- Added `internal/render` with deterministic text layout, PDF artifact bytes,
  pagination, wrapping, byte count, content hash, and preview lines.
- Added `domain.RenderedArtifact`, immutable rendered artifact storage methods,
  in-memory and Postgres implementations, and
  `migrations/0003_rendered_artifacts.sql`.
- Added `app.RenderService` to render a saved letter into a persisted PDF
  artifact through the application boundary.
- Added explicit render input-format rules for plain text, Markdown source
  text, and unsupported-format fallback.
- Added golden render fixtures for stable text layout, preview output, and PDF
  artifact metadata.
- Added pricing primitives that quote letters from rendered page count.
- Added a payment provider boundary with a deterministic fake payment provider.
- Added a checkout service that creates fake payment intents tied to rendered
  artifact hashes.
- Added durable payment intent domain/storage support and
  `migrations/0004_payment_intents.sql`.
- Added idempotent persistent checkout creation that saves a letter, stores the
  rendered PDF artifact, and records a payment intent for identified users.
- Added durable payment event storage, webhook-style payment status ingestion,
  and `migrations/0005_payment_events.sql`.
- Added payment webhook handling that records provider events, updates payment
  status, and advances paid letters to `payment_authorized`.
- Added Stripe-shaped webhook decoding and HMAC signature verification boundary
  with signed local tests.
- Added configurable fake payment providers so tests can exercise
  Stripe-shaped provider names without live Stripe calls.
- Added real Stripe test-mode payment providers that create PaymentIntents or
  hosted Checkout sessions with Stripe idempotency keys and artifact metadata.
- Added shared runtime env/store/payment-provider setup for multiple
  entrypoints.
- Added `cmd/snailmail-api` with `GET /healthz`, Stripe Checkout return pages,
  and `POST /webhooks/stripe`.
- Added HTTP webhook tests for signed Stripe delivery, duplicate event handling,
  invalid signatures, and missing webhook secret behavior.
- Added `migrations/0006_payment_checkout_url.sql` so hosted Checkout URLs are
  durable across idempotent checkout retries.
- Added saved contact/address-book domain and app service primitives.
- Added contact storage to the shared store interface, memory store, Postgres
  store, and reusable storage contract tests.
- Added `migrations/0007_contacts.sql` for durable saved recipient addresses.
- Added `migrations/0008_payment_provider_references.sql` for durable hosted
  Checkout Session IDs and Stripe PaymentIntent IDs.
- Added provider-reference reconciliation so Stripe `checkout.session.*` and
  `payment_intent.*` webhooks resolve to the same local payment intent.
- Added `app.PaymentStatusService` for a TUI-friendly payment status read
  model.
- Added a Terminal.shop-inspired TUI app shell with a launch splash, top-level
  write/account/checkout tabs, breadcrumbs, centered layout, stable footer
  shortcuts, and responsive two-panel content areas.
- Added a TUI account dashboard with account/access state, address book,
  recent mail, selected detail, autosave, and draft context.
- Added a TUI receipt-email field and sender/recipient grouped form layout.
- Added per-user payment-intent listing to the shared storage boundary,
  including memory/Postgres implementations and reusable storage contract
  coverage.
- Added payment-status list and latest-open-checkout read methods so account
  history and checkout resume can share the same application model.
- Added fulfillment submission and fulfillment event domain/storage primitives,
  memory/Postgres implementations, `migrations/0009_fulfillment.sql`, and
  shared storage contract coverage.
- Added `app.FulfillmentService` with idempotent paid-letter queueing,
  queued-submission provider submission, provider-event ingestion, fulfillment
  status reads, and letter lifecycle transitions.
- Added a deterministic fake fulfillment provider for non-mailing tests and
  local development.
- Added a Lob fulfillment adapter that submits persisted rendered PDFs with
  provider idempotency, Basic Auth, return-address config, and a live-key guard.
- Added Lob webhook signature verification, signed webhook parsing, duplicate
  event handling, and `POST /webhooks/lob` in `snailmail-api`.
- Added `cmd/snailmail-worker` to submit pending fulfillment submissions when
  `SNAILMAIL_FULFILLMENT_ENABLED=true`.
- Added nonterminal `submission_unknown` fulfillment status for ambiguous
  provider submission outcomes, leaving the letter queued instead of marking it
  terminally failed.
- Added `migrations/0011_fulfillment_unknown_active_index.sql` so databases
  that already applied `0009_fulfillment.sql` keep `submission_unknown`
  submissions inside the active per-letter uniqueness rule.
- Added `migrations/0013_fulfillment_worker_ops.sql` for fulfillment attempt
  counts, retry due-times, and worker lease fields.
- Added storage-backed fulfillment worker claims, retry scheduling, and
  exponential backoff policy.
- Added an app-layer `submission_unknown` recovery boundary for
  post-reconciliation retry release or manual failure.
- Added `cmd/snailmail-admin fulfillment unknown` commands to list unknown
  submissions, release a reconciled unknown for retry, or mark it failed.
- Added read-only fulfillment provider inspection through
  `FulfillmentService.InspectProviderSubmission`, fake-provider inspection, and
  Lob lookup by provider submission id or fulfillment metadata.
- Added `cmd/snailmail-admin fulfillment submissions` list, detail, and
  inspect-provider commands for operator-facing fulfillment triage.
- Added `FulfillmentWorkerObserver` and stable worker outcome logging fields
  for claimed/submitted/retry/unknown/failed/lease-conflict/submit-error counts.
- Added nonterminal `retry_exhausted` fulfillment status for submissions that
  reach the configured retry attempt limit and require operator review.
- Added `SNAILMAIL_FULFILLMENT_RETRY_MAX_ATTEMPTS` and retry-exhaustion alert
  routing through worker observations/logs.
- Added `cmd/snailmail-admin fulfillment submissions release-retry` for
  operator-reviewed retry release after the repeated failure cause is fixed.
- Added opt-in fulfillment worker loop mode with configurable cadence,
  jitter, worker-error backoff, and graceful signal shutdown while preserving
  the default one-shot worker mode.
- Added `FulfillmentAlertSink` and structured alert records so worker
  observations can be delivered to logs now and Slack/PagerDuty/email sinks
  later.
- Added loop-level `fulfillment_repeated_submit_errors` alerting after a
  configurable number of consecutive submit-error runs.
- Added `cmd/snailmail-admin fulfillment lob verify-test-submit` for
  operator-safe Lob test-mode submission verification with explicit
  confirmation, test-key-only enforcement, synthetic PDF content, response-shape
  validation against an explicit raw-status allowlist, and live-send rejection.
- Added `migrations/0014_fulfillment_retry_exhausted_active_index.sql` so
  retry-exhausted rows remain active for per-letter uniqueness.
- Added `docs/fulfillment-worker-operations.md` to define lease behavior,
  retry scheduling, and provider-reconciliation-first handling for
  `submission_unknown`.
- Added `docs/fulfillment-unknown-recovery.md` to document unknown-submission
  recovery policy and non-goals.
- Added `docs/lob-test-mode-fulfillment-verification.md` to document the exact
  safe Lob test-mode verification command and guardrails.
- Recorded a successful real Lob test-mode operator verification run with
  redacted provider output, `raw_status=processed`, and live sends disabled.
- Added `docs/fulfillment-live-send-readiness-checklist.md` to keep live Lob
  sends gated behind address validation/correction, routed alert readiness or
  explicit exception, one-shot pilot controls, and principal/product approval.
- Added checkout TUI polish around first-party short checkout links: the raw
  provider URL is hidden behind an explicit fallback action, `y` requests OSC
  52 clipboard copy with a visible manual-copy fallback, and displayed checkout
  links use safe OSC 8 hyperlinks.
- Added TUI fulfillment status rendering from the app fulfillment read model so
  paid letters can show queued/submitted/accepted/mailed/failure states without
  the TUI calling storage or provider adapters.
- Added a richer TUI account order-detail surface with keyboard selection
  across payment history and fulfillment read-model status in the selected
  order detail.
- Added saved-recipient selection during recipient compose from the app contact
  read model.
- Added TUI retry controls for failed, canceled, and expired checkout attempts
  through `CheckoutService.RetryPaymentIntentForUser`.
- Added production account/contact UX fixes so paid letters always show a
  visible mail state, Account order details open inside Account, payment
  actions use `p continue payment` or `p retry payment` only when relevant,
  saved recipients can be saved from compose through the app contact service,
  and `w write` after sending starts a fresh draft.
- Added windowed Account and saved-recipient lists so the selected row stays
  visible beyond four items, and repeated recipient saves now surface
  `Already saved` instead of creating duplicate address-book rows.
- Added Account saved-recipient edit flow through `ContactService.SaveContact`
  updates, local-session Account copy, compact narrow-terminal Account focus,
  and documented the missing contact-delete app/storage contract.
- Added first-party checkout-link and fulfillment variables to `.env.example`
  so local setup matches the new runtime surfaces.
- Added `app.CheckoutCoordinator` for the persistent Stripe checkout path so a
  first-party checkout link can exist before the hosted Stripe Checkout Session
  is created.
- Added token-specific Stripe success/cancel return URL orchestration through
  `/pay/{token}/success` and `/pay/{token}/cancel`.
- Added storage update methods and
  `migrations/0012_checkout_links_provider_session_partial_index.sql` so
  pre-provider checkout links can be created before a provider Session ID
  exists, then filled after Stripe responds.
- Added app-layer payment retry semantics that create a new local payment
  attempt row for the same letter/artifact after failed, canceled, or
  checkout-link-expired attempts.
- Added a wiring-level checkout service test proving
  `CheckoutService.CreatePaymentIntentForUser` delegates through an installed
  `CheckoutCoordinator`.
- Added terminal-facing retry controls on the checkout screen so retryable
  failed, canceled, or expired payments can create a fresh first-party checkout
  link through `CheckoutService.RetryPaymentIntentForUser`.
- Added an app-layer checkout attempt read model that groups retry payment rows
  by letter/artifact and exposes open, processing, paid, failed, canceled,
  expired, and superseded attempt states.
- Added first-party checkout route coverage for canceled and superseded
  attempts so stale links do not redirect to old provider sessions.
- Added `docs/order-payment-attempt-schema-design.md` as a design-only proposal
  for the future `MailOrder` plus `PaymentAttempt` boundary; no migrations were
  added in this slice.
- Added `migrations/0015_mail_orders_payment_attempts.sql` with the initial
  `mail_orders` and `payment_attempts` schema foundation.
- Added `domain.MailOrder`, `domain.PaymentAttempt`, storage methods, memory
  and Postgres implementations, and shared store contract tests for the new
  schema foundation.
- Added `internal/address` with an address-validation provider interface,
  provider-independent request/result types, and deterministic fake provider
  scenarios for deliverable, corrected, undeliverable, provider-error, and
  unknown-status outcomes.
- Added `domain.AddressValidation`, durable memory/Postgres snapshot storage,
  `migrations/0016_address_validations.sql`, and shared store contract tests
  for preserving user-entered and normalized provider address results.
- Added `app.AddressValidationService` and runtime
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake|lob` parsing, with `lob`
  intentionally left unwired until the Lob Address Verification adapter slice.
- Added a Lob US Address Verification adapter behind `internal/address`,
  including Basic Auth, `/v1/us_verifications` request construction,
  deliverability mapping, unknown-status fail-closed handling, redacted API
  errors, and local fake-HTTP tests.
- Added app-layer address validation gate read models and errors for missing,
  stale, unapproved, undeliverable, and provider-unavailable snapshots without
  including full addresses in errors.
- Added checkout and checkout-coordinator gates so provider payment creation
  requires an approved recipient validation snapshot, with the approved
  recipient validation ID persisted on letters and copied into mail orders.
- Added fulfillment gates so queueing requires an approved recipient snapshot
  and provider submission rechecks recipient plus configured return-address
  approval before submitting or mutating letter state.
- Added `migrations/0017_address_validation_gate_refs.sql` for durable
  recipient validation references on `letters` and `mail_orders`.
- Added a TUI-facing address validation review model and SSH preview flow for
  validating recipient addresses, showing normalized correction suggestions,
  approving deliverable/corrected snapshots, and blocking payment review until
  the current recipient input is approved.
- Tightened address validation approval to require the approving user ID at the
  app-service boundary, returning not-found for cross-user validation IDs.
- Added address-validation cost-control guidance: real Lob validation must stay
  explicit, snapshot-backed, and observable, with no provider calls from
  autosave, reconnect, preview rendering, account pages, or polling.
- Added a novelty-first business scope decision: optimize for delightful
  one-off terminal sends and low operating cost, not professional mail,
  CRM/accounting integrations, bulk-send workflows, or WYSIWYG document design.
- Changed launch planning to drop invite-only, whitelist, and mailed-invite
  mechanics from the MVP roadmap. Existing access-code support remains only as
  an optional local/operator control.
- Added `docs/address-correction-canonicalization-design.md` to define the
  principal invariant that approved normalized corrections become the canonical
  address used for preview, rendering, pricing, payment audit, and fulfillment,
  while preserving entered and normalized forms for support.
- Added recipient address canonicalization behavior: approving a normalized
  validation result updates the TUI draft, checkout renders/pays only canonical
  recipient input, and fulfillment rejects exact validation-ID or artifact
  mismatches before provider submission.
- Added first-class account return-address validation UX: users can save,
  explicitly validate, approve, and canonicalize a return address from the TUI
  Account settings path; fulfillment now prefers the approved account return
  address and rejects stale return validation IDs.
- Added checkout/webhook dual-write for new `MailOrder` and `PaymentAttempt`
  records while keeping legacy `payment_intents` as the active TUI/API read
  model.
- Added order/attempt sync coverage for pre-provider Stripe Checkout creation,
  retry supersession, paid webhook rollup, duplicate webhook idempotency, and
  expired Checkout Sessions.
- Added a dry-run-first admin backfill for historical `payment_intents` into
  `mail_orders` / `payment_attempts`, with consistency reporting before
  `--apply`.
- Added an operator rollout checklist for staging the order/attempt backfill,
  including dry-run report interpretation, apply gates, and stop-the-line
  mismatch codes.
- Preserved a staging-like Postgres dry-run report for the order/attempt
  backfill without running `--apply` or flipping read models.
- Documented the real staging backfill dry-run blocker: this session had no
  staging database target or backup/snapshot ID available, so no staging
  command was run.
- Preserved the real Fly staging order/attempt backfill dry-run report for
  `snailmail-staging`; both limited and full dry-runs scanned zero rows and
  reported zero issues, with no `--apply` or read-model flip.
- Added the staging Stripe checkout/webhook proof plan and documented that the
  current Fly app needs an SSH/TUI checkout-creation entrypoint before an
  end-to-end test checkout can be generated.
- Preserved the staging Stripe checkout/webhook proof blocker after verifying
  Fly `api`/`sshd` readiness: the private invite SSH command was not available
  to this session, so no checkout was created.
- Added TUI payment status refresh/polling after checkout creation, including
  paid, processing, failed, canceled, and waiting copy.
- Added TUI resume behavior for the latest open hosted Checkout when a known
  user opens checkout without an active draft.
- Added basic account-history and saved-recipient summaries in the TUI from
  `PaymentStatusService` and `ContactService`.
- Added domain and app unit tests.
- Added storage tests for identity lookup, identity revocation, draft updates,
  rendered artifacts, payment intents, payment events, letter events, and
  cross-user overwrite protection.
- Added focused TUI interaction tests for key handling, status rendering, send
  transition behavior, and render purity.

### Changed

- Updated the README Go prerequisite to match `go.mod`.
- Linked the README to the production direction and context documents.
- Made TUI status text derived from the active step instead of mutating model
  state during render.
- Wired the TUI preview through the app layer instead of local ad hoc trimming
  and placeholder logic.
- Wired the live SSH server to accept public-key auth, fingerprint keys, and
  auto-enroll users in the in-memory store.
- Wired TUI draft edits through `app.DraftService` for autosave.
- Wired Postgres storage behind the existing app/storage boundary when a
  database URL is configured.
- Changed invite codes from reusable static config into bootstrapped storage
  records that are consumed on first successful unknown-key login.
- Changed TUI preview to show PDF render artifact metadata and generated print
  preview lines.
- Changed TUI preview to support left/right page navigation for multi-page
  rendered letters.
- Changed TUI preview excerpts to shrink on short terminal heights.
- Changed paragraph rendering to preserve intentional paragraph breaks without
  multiplying blank lines.
- Changed the TUI send path to require an explicit review screen before creating
  a fake payment intent.
- Changed the live SSH server to use the persistent checkout service, so
  identified sessions store payment intents under idempotency keys.
- Changed the live SSH server to select `fake` or `stripe` payments via
  `SNAILMAIL_PAYMENT_PROVIDER`.
- Changed the runtime `stripe` provider to use hosted Stripe Checkout, which
  suits the SSH flow without terminal card entry or a publishable key.
- Changed TUI payment copy so it does not hardcode the fake provider.
- Changed the sent/payment screen to show the hosted Checkout URL when present.
- Changed payment status modeling to include Stripe's
  `requires_payment_method` and `processing` states.
- Changed runtime env loading to prefer `.env.local`, then `.env`, while
  preserving already-exported environment variables.
- Changed `.env.local` handling so local secrets stay out of git.
- Changed the TUI from a simple wizard chrome to a persistent app-style shell
  with direct `w`, `a`, and `c` navigation when the user is not editing text.
- Changed TUI form navigation so `tab` and `shift+tab` move between grouped
  sender, recipient, address, letter, preview, review, and account surfaces.
- Changed TUI preview, review, and checkout screens to use structured panels
  and compact responsive summaries instead of one large text block.
- Changed the live SSH server to inject contact and payment-status services
  into the TUI.
- Changed the checkout screen from "send is stubbed" copy to payment-state copy
  that tells the truth about waiting, paid, failed, canceled, and fulfillment
  not being wired yet.
- Changed Lob fulfillment submission to validate API key, live-send guard, and
  configured return name/address before worker submission can mutate paid
  letters.
- Changed checkout-link runtime config so non-local public base URLs and
  production-like environments must set a non-development
  `SNAILMAIL_CHECKOUT_LINK_SECRET`.
- Changed the Stripe provider boundary to accept per-request success/cancel
  URLs while preserving configured provider-level return URLs as fallback.
- Changed the runtime Stripe checkout path to prefer the coordinator-created
  short checkout URL and keep raw Stripe URLs as fallback presentation data.
- Changed payment status reads so expired checkout links are retryable instead
  of refreshable.
- Changed account order detail copy to point retryable orders back to the
  checkout screen's retry action without adding provider logic to the TUI.
- Changed `/pay/{token}`, `/pay/{token}/success`, and `/pay/{token}/cancel` to
  consult the app checkout attempt read model before redirecting or rendering
  return pages.
- Changed TUI payment/account labels to show superseded attempts and attempt
  counts when a retry chain exists.
- Changed fulfillment submission error handling so ambiguous provider/network
  errors become nonterminal `submission_unknown` outcomes and keep letters
  queued for recovery instead of marking them terminally failed.
- Changed address validation planning docs to define local status semantics:
  provider failures and unknown provider statuses fail closed as
  `provider_unavailable` and must not be treated as deliverable.
- Changed address-validation runtime config so
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob` now builds the Lob adapter when
  `LOB_API_KEY` is present.
- Changed `cmd/snailmail-worker` to claim due pending submissions with leases
  before submitting and to schedule retryable pending errors through shared
  storage.
- Changed fulfillment workers to validate provider submit config before
  claiming rows, and clarified `attempt_count` as claimed worker submission
  attempts rather than provider webhook updates.
- Changed unknown-submission retry release to require an explicit
  `--confirm-no-provider-mail` operator confirmation in the admin command.
- Changed Lob runtime config to accept optional `LOB_API_BASE_URL` for local
  inspection tests without changing the default Lob API endpoint.
- Changed TUI key handling and footer rendering to share an explicit action
  model, so visible shortcuts match the actions that can actually run.
- Changed TUI navigation to remove ambient `c checkout`; payment is now
  reached through contextual actions such as `p continue payment` and
  `p retry payment`.
- Changed user-facing TUI checkout copy toward contextual payment language,
  including payment panel labels, retry status, and payment-link wording.
- Changed recipient compose so saved recipients are visible but only become
  actionable after the user explicitly tabs into the saved-recipient picker.
- Changed Write preview/review progression to use `enter`/`ctrl+n`; `ctrl+s`
  no longer advances to review or creates payment.
- Changed Sender navigation so `enter`/`tab` move through sender fields,
  `esc`/reverse navigation walk back predictably, and `ctrl+n` can skip the
  optional receipt field.
- Changed the letter body to use `ctrl+n preview` instead of treating `tab` as
  a progress command.
- Changed Account-origin payment screens to show `esc account` and return to
  Account instead of using Review-oriented back navigation.
- Changed Account detail views so up/down move between sibling rows, tab/arrow
  moves to sibling sections, and local footers no longer repeat global
  `w write` / `q quit` actions.
- Changed Account to a single-active-focus menu/content model with overview,
  address book, recent mail, access, and settings sections. Address book and
  recent mail now open from the menu into one active list or detail view instead
  of showing multiple selected panels at once.
- Changed normal TUI customer surfaces to hide raw user, draft, payment, and
  artifact identifiers. Preview, review, payment, and Account order surfaces now
  use short `mail_...` references and quieter draft-save copy instead of
  internal IDs, hashes, and provider-shaped status rows.
- Changed address-check and payment-fallback TUI copy to use customer language:
  `check/use address`, `backup payment link`, and mailing-oriented statuses
  replace validation/approval/raw-provider/provider-settlement wording.

### Fixed

- Prevented `q` from quitting while a user is typing in a text input or
  textarea.
- Kept `q` as a quit shortcut on non-editing screens.
- Removed the surprising `enter close` payment-screen action; quitting remains
  explicit through `q`.
- Removed the unused stored SSH session from the TUI model.
- Prevented the stub send action from advancing when required draft fields are
  missing.
- Prevented later Stripe PaymentIntent webhooks from missing the payment intent
  created through hosted Checkout after the Checkout Session has completed.
- Prevented valid but unsupported Stripe events such as `customer.created` and
  `charge.succeeded` from producing noisy webhook failures; signed unsupported
  events are now acknowledged as ignored, while invalid signatures and unknown
  supported payment references still fail.
- Prevented top-level TUI tab shortcuts from capturing normal text input while
  a field is focused.
- Prevented long Stripe Checkout URLs from overflowing the TUI width by wrapping
  them inside the checkout panel.
- Kept the TUI shell height stable across welcome, account, and preview tabs.
- Prevented checkout resume from stealing focus when the user already has a
  complete draft ready for review.
- Prevented duplicate fulfillment workers from claiming and submitting the same
  pending fulfillment submission concurrently.
- Prevented canceled, failed, expired, and superseded checkout attempts from
  exposing stale checkout links through the first-party `/pay/{token}` bridge.
- Prevented Account dashboard, saved-recipient, and paid-order focus from
  showing checkout/payment actions that are not valid for the focused object.
- Prevented Enter in the recipient name field from unexpectedly applying a
  saved recipient.

### Verified

- `go test ./...`
- `go vet ./...`
- Postgres storage contract smoke test against local Docker Postgres.
- Postgres rendered-artifact migration and storage contract against local Docker
  Postgres.
- Postgres payment-intent migration and storage contract against local Docker
  Postgres.
- Postgres payment-event migration and storage contract against local Docker
  Postgres.
- Postgres provider-reference migration and storage contract against local
  Docker Postgres.
- Fulfillment domain, service, storage, runtime, Lob adapter, worker, and API
  webhook tests with `go test ./...`.
- Lob address verification adapter tests with
  `go test ./internal/address ./internal/runtime ./internal/app`.
- Stripe live test-mode Checkout smoke test using local `.env.local`
  credentials.
- `go test ./internal/app ./internal/api`
- `go test ./internal/app ./internal/api ./internal/tui`
