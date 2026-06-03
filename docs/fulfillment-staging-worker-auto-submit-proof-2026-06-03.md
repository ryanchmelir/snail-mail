# Fulfillment Staging Worker Auto-Submit Proof - 2026-06-03

Status: passed on Fly staging release `v41`.

This record preserves redacted evidence that the staging fulfillment worker
auto-submitted one fresh queued Lob test-mode fulfillment submission. It omits
full addresses, letter body text, checkout URLs, checkout tokens, provider
secrets, raw provider IDs, provider URLs, invite codes, database URLs,
screenshots, and PDF bytes.

## Scope

- Fly app: `snailmail-staging`
- Worker release under proof: `v41`
- Worker image: `deployment-01KT5P0EMEJ48X86PC7NE8AZT8`
- Explicit mail order: `order_3de10b989442acfe796f532a85649daf`
- Explicit fulfillment submission: `fulfill_fd603c229b583da1dacb3c38648056ab`
- Provider: `lob`
- Lob key mode: `test`
- Live sends: `false`

No `submit-lob-test` command was run. No manual one-shot worker command was
run. No operator broad worker sweep was started; the already configured staging
worker loop processed the existing pending row.

## Runtime Guardrails

Redacted runtime env from the worker process:

```text
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_WORKER_OWNER=staging-lob-worker
LOB_API_KEY_MODE=test
```

The staging worker ran in standard staging loop mode with Lob test credentials.
Production live-send guards were not changed.

## Fresh Pending Submission

Before the successful worker submit, the explicit fresh row was present as one
pending Lob submission:

```text
mail_order_paid_at: 2026-06-03T02:36:33Z
rendered_artifact_page_count: 3
artifact_matches_order: true
artifact_matches_submission: true
fulfillment_submission_status: pending
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: false
fulfillment_attempt_count: 0
fulfillment_lease_owner: -
recipient_validation_approved: true
recipient_validation_provider: lob
return_validation_approved: true
return_validation_provider: fake
ready_for_lob_test_paid_preflight: true
preflight_issue_count: 0
```

The row appeared through the paid-order queue boundary. I did not run
`snailmail-admin fulfillment queue paid-order` for this proof.

## Pre-Fix Failure Observed

The deployed `v40` worker claimed the row but failed before any Lob request
because the worker service was not wired to the stored address-validation
boundary and could not use the approved account return address:

```text
2026-06-03T02:37:31Z claimed=1 submitted=0 submit_errors=1
error="fulfillment configuration invalid: lob return address invalid: invalid argument: lob address invalid: lob address requires a name and at least two address lines"
```

Provider inspection before the fix found no Lob letter:

```text
provider_inspection_found: false
provider_inspection_match_count: 0
provider_inspection_message: no Lob letters found by fulfillment metadata
```

## Fix Deployed

Narrow code fix deployed to staging as release `v41`:

- `FulfillmentWorker` now builds `FulfillmentService` with
  `AddressValidationService`, so worker submissions use stored approved
  recipient and return validation evidence.
- Fulfillment now passes `ReturnAddress.MailingAddress()` to the provider path,
  matching the admin readiness view.
- The temporary Lob parser now accepts common one-line comma-separated US
  addresses such as `street, city, ST ZIP` while still rejecting incomplete
  addresses.

Deploy command:

```sh
flyctl deploy --config deploy/fly/staging/fly.toml --app snailmail-staging --strategy rolling --remote-only --depot=false
```

Release evidence:

```text
v41: complete
api: version 41, started, checks passing
sshd: version 41, started, checks passing
worker: version 41, started
worker standby: version 41, stopped
```

## Successful Worker Submit

After the previous lease expired, the `v41` worker claimed and submitted the
same explicit row:

```text
2026-06-03T02:50:20Z fulfillment worker outcome owner=staging-lob-worker claimed=1 submitted=1 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 duration_ms=810 error=""
```

Post-submit local state:

```text
letter_state: submitted_to_provider
fulfillment_submission_status: submitted
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: true
fulfillment_attempt_count: 7
fulfillment_next_attempt_at: -
fulfillment_lease_owner: -
```

`attempt_count=7` includes six pre-fix worker claims that failed before any Lob
request. Provider submission was created once, after `v41`.

## Provider Inspection

Read-only provider inspection by explicit submission found one Lob test-mode
letter:

```text
provider_inspection_supported: true
provider_inspection_provider: lob
provider_inspection_lookup_mode: provider_submission_id
provider_inspection_found: true
provider_inspection_match_count: 1
provider_inspection_submission_id: <redacted>
provider_inspection_raw_status: rendered
provider_inspection_status: accepted
provider_inspection_message: found Lob letter by provider submission id
```

This maps Lob raw status `rendered` to local inspection status `accepted`.

## Duplicate/Queue Checks

The next worker tick after the successful submit did not claim or submit
anything:

```text
2026-06-03T02:51:20Z fulfillment worker outcome owner=staging-lob-worker claimed=0 submitted=0 retry_scheduled=0 retry_exhausted=0 unknown=0 failed=0 skipped=0 lease_conflicts=0 submit_errors=0 duration_ms=7 error=""
```

Pending/problem queue check after provider inspection:

```text
snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 25
no fulfillment submissions matched
```

## Local Verification

```text
git diff --check: passed
go test ./...: passed
go vet ./...: passed
```

Focused coverage added:

- worker path submits a pending Lob test-mode row using stored approved return
  address evidence;
- duplicate worker lease test still proves only one provider submission;
- `submission_unknown` remains provider-reconciliation-first;
- Lob request parsing accepts one-line comma-separated US addresses without
  relaxing incomplete-address rejection.

## Remaining Follow-Ups

- Return-address validation for this staging order is still provider `fake`.
  This proof validates Lob fulfillment submission, not full Lob AV evidence for
  the return address.
- Production live sends remain blocked until the live-send readiness checklist
  is complete and principal/product approval is explicit.
