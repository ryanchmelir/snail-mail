# Lob Address Validation Target-Environment Switch Runbook

Date: 2026-05-30
Scope: operator checklist for switching a target environment's address
validation provider from `fake` to `lob`.

This runbook is a readiness checklist only. Do not switch staging or production
to Lob from this document without explicit owner approval for the target
environment. This runbook does not enable autocomplete, does not relax
fulfillment gates, and does not approve Lob live-send fulfillment.

## Environment And Secret Names

Set or verify values through the target environment's approved configuration
and secret-management path. Do not paste secret values into tickets, logs, or
run records.

Address validation switch:

```text
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER
LOB_API_KEY
LOB_API_BASE_URL
```

Storage and migrations:

```text
SNAILMAIL_STORAGE
SNAILMAIL_DATABASE_URL
DATABASE_URL
SNAILMAIL_RUN_MIGRATIONS
SNAILMAIL_MIGRATIONS_DIR
```

Postgres contract verification:

```text
SNAILMAIL_TEST_DATABASE_URL
```

Fulfillment guard names to verify unchanged:

```text
SNAILMAIL_FULFILLMENT_PROVIDER
SNAILMAIL_FULFILLMENT_ENABLED
SNAILMAIL_FULFILLMENT_LIVE_SENDS
```

Target state for the address-validation switch:

- `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER` is `lob`.
- `LOB_API_KEY` is present and belongs to the intended Lob account/mode for the
  target environment.
- `LOB_API_BASE_URL` is unset for real Lob. Set it only for fake local HTTP
  server tests.
- `SNAILMAIL_STORAGE` is `postgres` for shared staging or production.
- One of `SNAILMAIL_DATABASE_URL` or `DATABASE_URL` points to the target
  Postgres database.
- `SNAILMAIL_FULFILLMENT_LIVE_SENDS` remains `false` until the separate
  fulfillment live-send approval process is complete.

## Required Preflight

Complete every item before changing `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER` in
staging or production:

- Confirm the target release includes migrations through
  `0019_contact_address_validation_metadata.sql` and
  `0020_return_address_receipt_email.sql`.
- Confirm any integration migration-number conflicts have been renumbered
  before deployment.
- Confirm the target environment uses Postgres storage, not memory storage.
- Confirm the usage-report command runs against the target store.
- Confirm the pilot cost thresholds from
  `docs/address-validation-cost-launch-posture.md` are accepted by the owner.
- Confirm autocomplete remains out of scope and no autocomplete provider path is
  configured.
- Confirm checkout and fulfillment gates still reject missing, stale,
  unapproved, undeliverable, provider-unavailable, or mismatched address
  validation snapshots.
- Confirm live-send fulfillment guards remain disabled.

## Postgres Contract Requirement

The real Postgres store contract must pass before the switch:

```sh
SNAILMAIL_TEST_DATABASE_URL="$SNAILMAIL_TEST_DATABASE_URL" \
  go test -v ./internal/storage/postgres -run TestStoreContractPostgres -count=1
```

Record the result in the target environment run record. A skipped test because
`SNAILMAIL_TEST_DATABASE_URL` is missing is not sufficient for this switch.

## Usage Report And Cost Thresholds

Run the read-only usage report before the switch to establish the baseline, then
after each pilot window:

```sh
SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL="$SNAILMAIL_DATABASE_URL" \
  go run ./cmd/snailmail-admin address validations usage \
    --since "$PILOT_SINCE" \
    --until "$PILOT_UNTIL" \
    --provider lob \
    --lob-unit-cost-cents 5
```

Use exact UTC dates or RFC3339 timestamps for `PILOT_SINCE` and `PILOT_UNTIL`.
The command reads persisted validation snapshots only; it must not call Lob or
print full names/address lines.

Pause the pilot and roll back to `fake` if any threshold is crossed:

- Warning threshold: more than 25 Lob address verification requests in one UTC
  day.
- Hard stop: more than 50 Lob address verification requests in one UTC day.
- Hard stop: more than 100 Lob address verification requests across the initial
  pilot.
- Hard stop: more than 3 Lob address verification requests per intended pilot
  mailpiece after excluding one-time return-address setup checks.

## Switch Procedure

After preflight passes and the owner approves the target switch:

1. Set `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER` to `lob`.
2. Ensure `LOB_API_KEY` is present in the target secret manager.
3. Ensure `LOB_API_BASE_URL` is unset for real Lob.
4. Deploy or restart the target processes that load runtime config.
5. Run the usage report immediately after restart and record the baseline.
6. Run the manual QA checklist below.
7. Run the usage report again and confirm the only new Lob snapshots match the
   explicit manual QA validation actions.

## Manual QA Checklist

Saved-recipient reuse:

- A saved recipient with no reusable validation metadata shows `needs check`.
- Applying that saved recipient to a draft does not call Lob until the user
  explicitly checks the recipient address in Preview.
- Checking and approving the recipient address in Preview updates the draft to
  the approved canonical address before payment.
- Returning to the address book shows the saved recipient as `checked`.
- Applying the checked saved recipient later reuses the stored validation
  snapshot and does not increment the Lob usage count.
- Editing the saved recipient clears validation metadata and returns the saved
  recipient to `needs check`.

Return-address validation:

- Saving or editing the account return address clears any prior checked state.
- The account return address does not call Lob until the user explicitly runs
  the return-address check action.
- Approving a normalized return address stores the approved canonical return
  address and validation ID.
- Navigating away, reconnecting, or reopening account settings shows the stored
  return-address review state without calling Lob.
- Fulfillment gate checks accept only the approved current return address and
  fail closed for missing, stale, unapproved, undeliverable, or
  provider-unavailable snapshots.

## Rollback To Fake Provider

If cost thresholds are crossed, QA finds an unexpected provider-call path, or
operators cannot explain the Lob usage count:

1. Set `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER` to `fake`.
2. Deploy or restart the target processes that load runtime config.
3. Run the usage report with `--provider lob` for the affected window and record
   the final Lob count.
4. Stop new pilot traffic until the cause is reviewed.
5. Keep fulfillment live sends disabled.

Rollback does not delete existing validation snapshots. Already stored Lob
snapshots remain audit/support records, but new explicit address checks use the
fake provider after the restarted process loads the rollback config.

## Launch Notes To Record

The target environment run record should include:

- target environment name;
- deployed commit;
- Postgres contract result;
- migration status;
- switch approval reference;
- baseline usage-report output;
- manual QA result;
- post-QA usage-report output;
- any rollback action and final Lob usage count.
