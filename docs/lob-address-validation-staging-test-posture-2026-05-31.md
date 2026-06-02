# Lob Address Validation Staging Test-Mode Posture

Date: 2026-05-31
Status: prepared for Platform-owned staging config/deploy.

This document prepares the staging-only switch from fake address validation to
Lob test-mode address validation. It does not switch staging by itself, does
not change production config, does not enable autocomplete, and does not relax
checkout or fulfillment gates.

Use `docs/lob-address-validation-switch-runbook-2026-05-30.md` as the source
of truth for the target switch checklist, cost thresholds, rollback to `fake`,
and saved-recipient / return-address manual QA.

## Scope

In scope:

- staging only;
- `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob`;
- `LOB_API_KEY` mode `test` only;
- provider-visible explicit recipient and return-address checks;
- usage/cost report evidence from durable validation snapshots;
- saved-recipient reuse and return-address reuse checks proving repeat use does
  not create unnecessary provider calls.

Out of scope:

- production config;
- live Lob fulfillment sends;
- address autocomplete;
- passive/background validation from autosave, reconnect, account pages,
  polling, passive preview, checkout, or fulfillment;
- checkout or fulfillment gate relaxation.

## Platform Coordination Point

Address owns this posture and QA evidence. Platform owns the actual staging
config/deploy route.

At preparation time, this address branch was based on:

```text
main commit: 1f160501925c64cb7bd490a17c8e896b9714b71b
short SHA: 1f16050
```

The latest committed staging deploy record found in this repository is
`docs/staging-main-b8e159e-deploy-2026-05-31.md`, which records
`address_provider=fake`. Platform should record the actual deployed commit,
Fly release, and runtime env evidence after it deploys the approved current
main for this staging test.

## Required Runtime Posture

Before manual QA starts, Platform must provide runtime evidence from the staging
API process without printing secrets:

```text
SNAILMAIL_ENV=staging
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_STORAGE=postgres
LOB_API_KEY_MODE=test
LOB_API_BASE_URL=unset
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
```

Stop if `LOB_API_KEY_MODE` is `live`, `missing`, or `unknown`. Stop if
`LOB_API_BASE_URL` is set for this real Lob test-mode pass. Stop if any
fulfillment live-send guard is enabled.

Example staging env check shape:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "for k in SNAILMAIL_ENV SNAILMAIL_ADDRESS_VALIDATION_PROVIDER SNAILMAIL_STORAGE SNAILMAIL_FULFILLMENT_PROVIDER SNAILMAIL_FULFILLMENT_ENABLED SNAILMAIL_FULFILLMENT_WORKER_LOOP SNAILMAIL_FULFILLMENT_LIVE_SENDS; do if printenv \"$k\" >/dev/null 2>&1; then printf \"%s=%s\n\" \"$k\" \"$(printenv \"$k\")\"; else echo \"$k=missing\"; fi; done; case \"${LOB_API_KEY:-}\" in test_*) echo LOB_API_KEY_MODE=test;; live_*) echo LOB_API_KEY_MODE=live;; \"\") echo LOB_API_KEY_MODE=missing;; *) echo LOB_API_KEY_MODE=unknown;; esac; if printenv LOB_API_BASE_URL >/dev/null 2>&1; then echo LOB_API_BASE_URL=set; else echo LOB_API_BASE_URL=unset; fi"'
```

## Preflight Evidence

Before Platform switches staging, record:

- deployed commit and Fly release under test;
- confirmation that production config is unchanged;
- confirmation that staging currently reports
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake`;
- confirmation that the deployed `LOB_API_KEY` mode is `test`;
- current Postgres contract status from
  `docs/lob-address-validation-target-evidence-2026-05-31.md`;
- baseline read-only usage report for the intended QA window.

The real Postgres store contract remains required before a future launch
switch. If an approved `SNAILMAIL_TEST_DATABASE_URL` is still unavailable,
record that the contract is pending rather than pretending a skipped local
contract is passing evidence.

Baseline usage command shape:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin address validations usage --since 2026-05-31T00:00:00Z --until 2026-06-01T00:00:00Z --provider lob --lob-unit-cost-cents 5"'
```

The report must not print names or address lines. It reads stored snapshots
only and must not call Lob.

## Staging Test-Mode Manual QA

Use Lob's documented test-mode sample request values so the test key produces
known response shapes. The adapter detects documented fixture values in the
first address line and sends Lob the fixture as `primary_line` with a
five-digit `zip_code`, omitting ordinary city/state components for fixture
requests. This matches Lob's US Verifications Test Env contract.

Operator fixture proof after deploy:

```sh
./snailmail-admin address validations lob-test-fixtures \
  --confirm-lob-test-mode
```

The command runs the documented `deliverable`, `missing unit`, `incorrect
unit`, and `undeliverable block match` fixtures plus one arbitrary real-looking
address. The arbitrary address must report
`test_mode_cannot_verify_arbitrary_address`, not real deliverability proof.

Suggested recipient sample:

```text
Recipient: Staging AV Recipient
Address:
deliverable
New York, NY 11111
```

Suggested corrected/needs-review sample:

```text
Recipient: Staging AV Correction
Address:
missing unit
New York, NY 11111
```

Suggested return-address sample:

```text
Name: Staging Return
Address:
deliverable
New York, NY 11111
```

Saved-recipient reuse:

1. Record the baseline usage report for `--provider lob --purpose recipient`.
2. Create or edit a saved recipient so it shows `needs check`.
3. Apply the saved recipient to a draft.
4. Navigate to Preview and explicitly run the address check.
5. Approve the normalized/canonical address if the review is usable.
6. Confirm the draft/customer-visible address becomes the approved canonical
   address before payment.
7. Confirm the saved recipient now shows `checked`.
8. Reapply the checked saved recipient and navigate through preview without
   pressing the check action.
9. Rerun the usage report and confirm the only recipient increment is the
   explicit check from step 4.
10. Edit the saved recipient and confirm it returns to `needs check`.

Return-address reuse:

1. Record the baseline usage report for `--provider lob --purpose return`.
2. Save or edit the account return address and confirm any prior checked state
   is cleared.
3. Explicitly run the return-address check action.
4. Approve the normalized/canonical return address if the review is usable.
5. Leave and reopen Account settings.
6. Rerun the usage report and confirm reopening Account settings did not create
   another return-address check.
7. Confirm fulfillment gate/readiness checks still require the approved current
   return address and still fail closed for missing, stale, unapproved,
   undeliverable, or provider-unavailable snapshots.

Passive path check:

- During the QA window, navigate Write, Preview, Account, reconnect, and
  checkout review without pressing address-check actions.
- Rerun the usage report after those passive actions.
- Stop and roll back if Lob snapshot counts increase without a matching
  explicit user-triggered check.

## Expected Usage Evidence

For the minimal QA above, expected new Lob validation snapshots are:

```text
recipient explicit check: +1 per explicit Preview check
saved-recipient reuse: +0
return-address explicit check: +1 per explicit Account return-address check
return-address passive reuse: +0
autosave/reconnect/passive preview/checkout/fulfillment: +0
```

Record the pre-QA and post-QA aggregate report output. Do not record full
addresses, names, checkout URLs, provider response bodies, or raw secrets.

## What Lob Test Mode Proves

Lob test mode can prove:

- staging runtime can instantiate the Lob address-validation provider;
- staging can authenticate to Lob with Basic Auth using a test key;
- explicit TUI address-check actions create durable snapshots with provider
  `lob`;
- local mapping handles Lob response statuses and fail-closed behavior for the
  sample response shapes exercised;
- usage reporting observes the resulting snapshots without calling Lob;
- saved-recipient and return-address reuse avoid repeat checks when approved
  validation metadata still matches.

Lob test mode does not prove:

- real deliverability for arbitrary staging addresses;
- live USPS/CASS correction or standardization for arbitrary input;
- that a person at a deliverable address can or will receive a mailpiece;
- production Lob credentials, billing, or live fulfillment behavior;
- address autocomplete behavior.

Official Lob docs reviewed on 2026-06-01:

- [Lob API docs: US Verifications](https://docs.lob.com/#tag/US-Verifications)
  describe a test environment where specific `address`/`primary_line` values
  produce sample responses, and where test-key requests otherwise validate
  required fields but return empty values unless specific sample values are
  provided.
- [Lob API docs: Intl Verifications](https://docs.lob.com/#tag/Intl-Verifications)
  state that the test key does not perform actual verification, correction, or
  standardization for international addresses.
- [Lob AV best practices](https://help.lob.com/address-verification/av-best-practices)
  distinguish deliverable addresses from guaranteed successful receipt by the
  intended recipient.

## Rollback

Use the Platform-owned config route to return staging to:

```text
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake
```

Then deploy or restart the affected staging processes and rerun the runtime env
check. Existing Lob snapshots remain durable audit records; new explicit
address checks should use the fake provider after rollback.

Rollback immediately if:

- `LOB_API_KEY_MODE` is not `test`;
- usage counts increase without explicit address-check actions;
- QA exposes a passive/background provider call;
- checkout or fulfillment gates behave less strictly than before;
- production config is touched;
- autocomplete appears in the flow.

## Evidence Record Fields

Platform/Address should record:

```text
target_environment: staging
deployed_commit:
fly_release:
address_provider_before: fake
address_provider_after: lob
lob_api_key_mode: test
lob_api_base_url: unset
production_config_changed: no
postgres_contract_status:
usage_baseline:
saved_recipient_manual_qa:
return_address_manual_qa:
passive_path_usage_check:
usage_post_qa:
rollback_required:
rollback_result:
```
