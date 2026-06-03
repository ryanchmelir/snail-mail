# Address Postgres Regression Evidence - 2026-06-03

Status: passed against the approved scratch Postgres target.

## Scope

Keep address behavior frozen for launch and run current-main regression
evidence for:

- structured address persistence;
- canonical selected-address reuse;
- saved-recipient reuse without duplicate provider calls;
- support-summary redaction;
- no full address lines in support/operator output.

No deliverability logic, autocomplete, provider switching, fulfillment gates,
production config, or UX behavior changed.

## Target

- Worktree: `/Users/ryanchmelir/Documents/GitHub/snail-mail-address`
- Branch: `codex/address-deliverability-postgres-regression`
- Current main commit under test: `1db209d`
- Evidence timestamp: `2026-06-03T01:13:17Z`
- Scratch Postgres target: local Docker Compose container
  `snail-mail-postgres-1`, healthy, mapped on local port `54329`
- Test database URL handling: supplied only through `SNAILMAIL_TEST_DATABASE_URL`
  for test commands; not recorded in this evidence

The local process environment initially did not expose
`SNAILMAIL_TEST_DATABASE_URL`, so the run used the repo-local disposable
Postgres scratch target. The live staging database was not used as a destructive
store-contract target.

## Store Contract

Command:

```sh
SNAILMAIL_TEST_DATABASE_URL=<scratch-postgres-url> \
  go test -v ./internal/storage/postgres -run TestStoreContractPostgres -count=1
```

Result:

```text
--- PASS: TestStoreContractPostgres (2.13s)
    --- PASS: TestStoreContractPostgres/identity_lifecycle
    --- PASS: TestStoreContractPostgres/invite_lifecycle
    --- PASS: TestStoreContractPostgres/draft_lifecycle
    --- PASS: TestStoreContractPostgres/contact_lifecycle
    --- PASS: TestStoreContractPostgres/structured_address_fields
    --- PASS: TestStoreContractPostgres/return_address_lifecycle
    --- PASS: TestStoreContractPostgres/address_validation_lifecycle
    --- PASS: TestStoreContractPostgres/address_validation_usage
    --- PASS: TestStoreContractPostgres/letter_events
    --- PASS: TestStoreContractPostgres/rendered_artifact_lifecycle
    --- PASS: TestStoreContractPostgres/payment_intent_lifecycle
    --- PASS: TestStoreContractPostgres/mail_order_and_payment_attempt_lifecycle
    --- PASS: TestStoreContractPostgres/fulfillment_submission_lifecycle
    --- PASS: TestStoreContractPostgres/cross-user_draft_overwrite_rejected
    --- PASS: TestStoreContractPostgres/cross-user_letter_overwrite_rejected
PASS
ok  	github.com/ryanchmelir/snail-mail/internal/storage/postgres	2.365s
```

Coverage:

- `structured_address_fields` proved structured contact and return-address
  fields persist and legacy line-address records remain readable.
- `contact_lifecycle` proved saved-recipient validation metadata persists and
  edited contacts clear validation metadata.
- `return_address_lifecycle` proved return-address validation metadata persists
  and invalid/stale metadata is rejected.
- `address_validation_lifecycle` proved validation snapshots, approvals,
  selected-address fingerprints, evidence, and approval lookup persist.
- `mail_order_and_payment_attempt_lifecycle` proved recipient validation IDs
  remain attached through order/payment storage.

## App Contract Smoke

An uncommitted temporary Postgres smoke test was added under `internal/app`,
run, and then removed before commit.

Command:

```sh
SNAILMAIL_TEST_DATABASE_URL=<scratch-postgres-url> \
  go test -v ./internal/app -run TestAddressPostgresRegressionEvidence -count=1
```

Result:

```text
=== RUN   TestAddressPostgresRegressionEvidence
--- PASS: TestAddressPostgresRegressionEvidence (0.18s)
PASS
ok  	github.com/ryanchmelir/snail-mail/internal/app	0.424s
```

Coverage:

- Saved a structured recipient through `ContactService` and reloaded it from
  Postgres with structured fields intact.
- Validated a structured recipient through `AddressValidationService` with a
  counting Lob-shaped provider.
- Reused the selected canonical address through structured fields whose mailing
  render adds comma formatting while provider-normalized selected lines omit the
  comma.
- Confirmed canonical reuse did not call the provider again.
- Attached the approved validation to the saved recipient and confirmed
  `ReviewSavedRecipientValidation` reused the saved metadata without another
  provider call.
- Confirmed `SupportSummaryForValidation` returned safe labels and metadata:
  `standardized_for_mailing`, `safe_standardization`, provider `lob`, mode
  `test`, validation present, approval present.

Provider-call evidence from the smoke:

```text
first explicit validation calls: 1
after canonical selected-address reuse: 1
after saved-recipient reuse: 1
duplicate provider calls: 0
```

## Operator Output Redaction

An uncommitted temporary Postgres smoke test was added under
`cmd/snailmail-admin`, run, and then removed before commit.

Command:

```sh
SNAILMAIL_TEST_DATABASE_URL=<scratch-postgres-url> \
  go test -v ./cmd/snailmail-admin -run TestAddressPostgresOperatorOutputRegressionEvidence -count=1
```

Result:

```text
=== RUN   TestAddressPostgresOperatorOutputRegressionEvidence
--- PASS: TestAddressPostgresOperatorOutputRegressionEvidence (2.28s)
PASS
ok  	github.com/ryanchmelir/snail-mail/cmd/snailmail-admin	2.852s
```

Coverage:

- Ran `payments orders detail` against Postgres-backed paid-order fixtures and
  verified recipient/return support-summary fields were present.
- Ran `payments orders support-lookup` against Postgres-backed support fixtures
  and verified recipient/return summaries reported safe checked states.
- Asserted operator output did not include recipient/sender names, full address
  lines, letter body text, preview text, checkout URLs, or raw provider-like
  IDs from the fixture data.

## Guardrails

- Temporary evidence tests were removed before commit.
- No provider calls were made to Lob; the counting provider was local and
  deterministic.
- No full addresses, provider payloads, checkout tokens, raw provider IDs,
  secrets, or database URLs are recorded here.
- No address behavior, UX behavior, provider selection, autocomplete,
  fulfillment behavior, staging config, or production config changed.
