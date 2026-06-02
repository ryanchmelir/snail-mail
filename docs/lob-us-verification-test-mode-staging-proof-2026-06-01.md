# Lob US Verification Test-Mode Staging Proof - 2026-06-01

Status: passed.

This record verifies the Lob US Verification test-mode request-shape fix against
the real Lob test-mode endpoint from Fly staging. It is provider-visible
integration evidence, not proof of real deliverability for arbitrary addresses.

## Release

```text
branch: codex/address-deliverability-lob-test-fixtures
commit: d82669f
fly_app: snailmail-staging
release: v22
image: registry.fly.io/snailmail-staging:deployment-01KT1WR18ZGBWB8YG4FQ6E0BTA
deployed_at: 2026-06-01T15:29Z
```

Deploy command:

```sh
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

Deploy result: both `api` and `sshd` machines reached a good state. Health
check returned `ok`.

## Runtime Guardrails

Command:

```sh
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "for k in SNAILMAIL_ADDRESS_VALIDATION_PROVIDER SNAILMAIL_STORAGE SNAILMAIL_FULFILLMENT_ENABLED SNAILMAIL_FULFILLMENT_WORKER_LOOP SNAILMAIL_FULFILLMENT_LIVE_SENDS; do if printenv \"$k\" >/dev/null 2>&1; then printf \"%s=%s\n\" \"$k\" \"$(printenv \"$k\")\"; else echo \"$k=missing\"; fi; done; case \"${LOB_API_KEY:-}\" in test_*) echo LOB_API_KEY_MODE=test;; live_*) echo LOB_API_KEY_MODE=live;; \"\") echo LOB_API_KEY_MODE=missing;; *) echo LOB_API_KEY_MODE=unknown;; esac; if printenv LOB_API_BASE_URL >/dev/null 2>&1; then echo LOB_API_BASE_URL=set; else echo LOB_API_BASE_URL=unset; fi"'
```

Observed:

```text
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_STORAGE=postgres
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
LOB_API_KEY_MODE=test
LOB_API_BASE_URL=unset
```

## Fixture Proof

Command:

```sh
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && ./snailmail-admin address validations lob-test-fixtures --confirm-lob-test-mode"'
```

Observed:

```text
lob_address_validation_test_fixtures=true
address_provider: lob
lob_api_key_mode: test
lob_api_base_url: unset
case_count: 5
passed: true
operator_note: Lob test mode proves request-shape and documented fixture handling only; arbitrary real-looking addresses are not real deliverability proof
CASE                       PURPOSE    STATUS                DELIVERABILITY              CORRECTION      DECISION                    REASONS                       TEST_MODE_NOTE
deliverable                recipient  deliverable           deliverable                 none            auto_continue               lob_test_fixture_deliverable  documented_fixture
missing_unit               recipient  needs_correction      deliverable_missing_unit    missing_unit    needs_user_choice           provider_missing_unit         documented_fixture
incorrect_unit             recipient  needs_correction      deliverable_incorrect_unit  incorrect_unit  needs_user_choice           provider_incorrect_unit       documented_fixture
undeliverable_block_match  recipient  undeliverable         undeliverable               unknown         block_undeliverable         provider_undeliverable        documented_fixture
arbitrary_real_looking     recipient  provider_unavailable  undeliverable               unknown         block_provider_unavailable  lob_test_fixture_required     test_mode_cannot_verify_arbitrary_address
```

Acceptance checks:

- `deliverable` succeeded as `deliverable` / `auto_continue`.
- `missing unit` produced `needs_correction` / `needs_user_choice`.
- `incorrect unit` produced `needs_correction` / `needs_user_choice`.
- `undeliverable block match` blocked as `undeliverable`.
- The arbitrary real-looking address did not become real deliverability proof;
  it failed closed as `provider_unavailable` with
  `lob_test_fixture_required` and the note
  `test_mode_cannot_verify_arbitrary_address`.

## Usage Evidence

Command:

```sh
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && ./snailmail-admin address validations usage --since 2026-06-01T00:00:00Z --until 2026-06-02T00:00:00Z --provider lob --lob-unit-cost-cents 5"'
```

Observed relevant rows:

```text
address_validation_usage=true
generated_at: 2026-06-01T15:29:48Z
provider_filter: lob
total_requests: 16
lob_requests: 16
lob_estimated_cost_usd: 0.8000
operator_note: counts come from persisted validation snapshots; no address text is included

lob recipient deliverable deliverable none deliverable: 1 request
lob recipient needs_correction deliverable_incorrect_unit incorrect_unit deliverable_incorrect_unit: 1 request
lob recipient needs_correction deliverable_missing_unit missing_unit deliverable_missing_unit: 1 request
lob recipient provider_unavailable undeliverable unknown undeliverable: 1 request
lob recipient undeliverable undeliverable unknown undeliverable: 1 request
```

The five recipient rows above are the fixture-proof deltas from this command.
Older return-address rows in the same UTC window are historical staging
attempts and remain useful context for why this fix was needed.

## What This Proves

This proves staging can authenticate to Lob test mode, send Lob's documented US
Verification fixture request shape, map deliverable/correction/undeliverable
fixtures into local decisions, and fail closed for arbitrary non-fixture
addresses under a test key.

This does not prove live USPS/CASS deliverability for arbitrary addresses,
production Lob credentials or billing, address autocomplete, or live mail
fulfillment.
