# Structured Lob Validation Production-Readiness Proof - 2026-06-01

Status: structured Lob staging proof passed on Fly release v25. The real
Postgres store contract remains blocked locally because no approved
`SNAILMAIL_TEST_DATABASE_URL` is available.

This record is intentionally redacted. It does not include names, address
lines, invite codes, database URLs, API keys, provider object IDs, checkout
tokens, or letter contents.

## Scope

- Prove recipient validation uses structured app input and Lob evidence.
- Prove return-address validation uses structured app input and Lob evidence.
- Prove saved-recipient reuse creates no duplicate Lob validation snapshot.
- Prove sender-profile return-address review creates no duplicate Lob validation
  snapshot after approval.
- Record Lob usage deltas and provider mode without printing addresses.
- Run the real Postgres store contract when Platform provides an approved test
  database target.

Out of scope: autocomplete, production config, live-send gates, fulfillment
behavior changes, and production provider switches.

## Operator Proof Command

After this slice is deployed to staging, run:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode"'
```

The command creates one isolated proof user, runs exactly one structured
recipient validation and exactly one structured return-address validation
through app services, stores/approves the relevant records, then reviews saved
recipient and sender profile reuse paths. It prints provider mode, fixture
flags, statuses, decisions, usage deltas, and reuse snapshot deltas only.

Expected pass shape:

```text
structured_lob_validation_proof=true
storage: postgres
address_provider: lob
lob_api_key_mode: test
lob_api_base_url: unset
usage_delta_lob_requests: 2
usage_delta_recipient_requests: 1
usage_delta_return_requests: 1
case=structured_recipient purpose=recipient input=structured provider=lob provider_mode=test provider_fixture=true status=deliverable decision=auto_continue ... reuse_created_snapshots=0 passed=true
case=structured_return_address purpose=return input=structured provider=lob provider_mode=test provider_fixture=true status=needs_correction decision=needs_user_choice ... reuse_created_snapshots=0 passed=true
passed: true
```

Lob test mode proves provider-visible request/response integration for
documented fixtures only. It does not prove real deliverability for arbitrary
addresses.

## Local Verification

Focused admin tests prove the command uses structured app inputs, observes Lob
test-mode provider evidence, records usage deltas, and creates exactly two
mocked Lob HTTP requests:

```bash
go test ./cmd/snailmail-admin -run 'TestAdminStructuredLobProof|TestAdminAddressValidationLobTestFixtures|TestAdminAddressValidationUsage' -count=1 -v
```

Result: passed.

The structured request-body contract remains covered by:

```bash
go test ./internal/address -run TestLobProviderUSVerificationTestModeRequestBodies -count=1 -v
```

Result: passed.

## Current Staging State

Observed Fly staging state:

```text
app: snailmail-staging
api machine version: 25
sshd machine version: 25
api checks: 1/1 passing
sshd checks: 1/1 passing
```

Attempted command before this slice was deployed:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && ./snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode"'
```

Observed result: staging returned usage help and
`unknown address validations command "structured-lob-proof"`. No structured Lob
proof was run from staging because the deployed admin binary does not yet
contain the command.

This pre-deploy blocker is superseded by the Fly release v25 run below.

Redacted baseline usage report for the June 1 UTC window:

```text
generated_at: 2026-06-01T18:13:10Z
window_since: 2026-06-01T00:00:00Z
window_until: 2026-06-02T00:00:00Z
provider_filter: lob
total_requests: 23
approved_requests: 2
lob_requests: 23
lob_estimated_cost_usd: 1.1500
recipient requests: 11
return requests: 12
```

The usage report reads persisted snapshots only and does not call Lob.

## Fresh Staging Proof

Platform deployed integrated build `f706dc8` as Fly release v25, including the
`structured-lob-proof` admin command.

Command run:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode"'
```

Redacted output:

```text
structured_lob_validation_proof=true
storage: postgres
address_provider: lob
lob_api_key_mode: test
lob_api_base_url: unset
usage_before_lob_requests: 30
usage_before_recipient_requests: 17
usage_before_return_requests: 13
usage_after_lob_requests: 32
usage_after_recipient_requests: 18
usage_after_return_requests: 14
usage_delta_lob_requests: 2
usage_delta_recipient_requests: 1
usage_delta_return_requests: 1
postgres_contract: not_run_by_this_command
case=structured_recipient purpose=recipient input=structured provider=lob provider_mode=test provider_fixture=true status=deliverable decision=auto_continue correction=none approval_present=true validation_delta=1 reuse_created_snapshots=0 passed=true
case=structured_return_address purpose=return input=structured provider=lob provider_mode=test provider_fixture=true status=needs_correction decision=needs_user_choice correction=missing_unit approval_present=true validation_delta=1 reuse_created_snapshots=0 passed=true
passed: true
```

Acceptance checks:

```text
structured recipient uses Lob test-mode evidence: pass
structured return address uses Lob test-mode evidence: pass
saved-recipient reuse creates duplicate snapshots: no
sender-profile reuse creates duplicate snapshots: no
usage delta matches explicit checks only: pass
address/name/provider payload/secret leakage in recorded output: none
```

## Postgres Contract

Local environment check:

```text
SNAILMAIL_TEST_DATABASE_URL: missing
```

The real Postgres store contract was not run in this slice because no approved
test database URL is available in the local environment. Run and record:

```bash
SNAILMAIL_TEST_DATABASE_URL=<approved-test-target> \
  go test ./internal/storage/postgres -run TestStoreContractPostgres -count=1 -v
```

Observed local contract command without an approved target:

```text
=== RUN   TestStoreContractPostgres
    store_integration_test.go:19: set SNAILMAIL_TEST_DATABASE_URL to run Postgres storage contract tests
--- SKIP: TestStoreContractPostgres (0.00s)
PASS
```

## Guardrails

- Production config changed: no.
- Staging config changed by this branch: no.
- Autocomplete enabled: no.
- Live-send gates relaxed: no.
- Fulfillment behavior changed: no.
- Full names/address lines printed in proof output: no.
