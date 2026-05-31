# Lob Address Validation Target Evidence

Date: 2026-05-31
Status: prepared; Postgres contract evidence pending an approved test target.

This document records the evidence needed before a future target-environment
switch from `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake` to `lob`. It does not
switch staging or production to Lob, does not enable autocomplete, and does not
relax checkout or fulfillment gates.

Use `docs/lob-address-validation-switch-runbook-2026-05-30.md` as the source
of truth for cost thresholds, rollback to `fake`, and saved-recipient /
return-address manual QA.

## Current Main And Deployment Coordination

Address worktree branch point:

```text
main commit: 90a9774819035c487fd219fd05bcb287e4db1e72
short SHA: 90a9774
```

The latest committed staging deploy record found in this repository is
`docs/staging-main-deploy-update-2026-05-30.md`, which records reviewed commit
`9aeb868ec9951527148f4e28e977ccca7b519d2c`. That record is older than the
branch-point `main` commit above.

Before running target-environment evidence for a future Lob switch, Platform
must provide or record proof that the approved target has current `main`
deployed, or name the exact reviewed release commit that should be tested. Do
not treat an older staging deploy record as current-main evidence.

## Approved Postgres Test Target

The Postgres store contract is a destructive integration test. Its setup
truncates application tables, including users, invites, letters, drafts,
contacts, address validations, rendered artifacts, payment rows, and
fulfillment rows.

Therefore, `SNAILMAIL_TEST_DATABASE_URL` must point only at an approved
Postgres test target:

- a scratch database created for this contract run;
- a disposable restored snapshot approved by Platform; or
- another explicitly approved non-production Postgres target.

Do not point `SNAILMAIL_TEST_DATABASE_URL` at live staging or production
application data. Do not commit or paste the database URL.

## Contract Route

Run the contract from a checked-out copy of the exact approved commit with a Go
toolchain and network access to the approved Postgres test target.

The Fly staging runtime image packages built binaries and migrations, not the
Go test source/toolchain, so the normal route is a CI job, Platform runner, or
operator checkout at the exact commit.

Command:

```sh
SNAILMAIL_TEST_DATABASE_URL="$SNAILMAIL_TEST_DATABASE_URL" \
  go test -v ./internal/storage/postgres -run TestStoreContractPostgres -count=1
```

If the command is run outside the repository root, set:

```sh
SNAILMAIL_TEST_MIGRATIONS_DIR="$SNAILMAIL_TEST_MIGRATIONS_DIR"
```

The pass/fail record must include:

- target environment name;
- approved test-target class, without the URL;
- reviewed commit SHA;
- command used;
- pass/fail/skip result;
- failure output if any, redacted for secrets and customer data.

A skipped test because `SNAILMAIL_TEST_DATABASE_URL` is missing is not passing
evidence.

## Local Status

Local check from the address worktree:

```text
command: go test -v ./internal/storage/postgres -run TestStoreContractPostgres -count=1
result: skipped
reason: SNAILMAIL_TEST_DATABASE_URL is not set
```

This preserves the existing follow-up. It is not sufficient for a future
provider switch.

## Future Switch Evidence Packet

Before a future target switch request is approved, collect this packet:

- Platform proof that the approved target is running the reviewed current-main
  commit.
- Approved Postgres test-target description and backup/snapshot reference if a
  restored target is used.
- Passing Postgres store contract output from the exact approved commit.
- Baseline read-only address-validation usage report from the target store.
- Confirmation that `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER` remains `fake`
  until the switch window.
- Confirmation that autocomplete remains out of scope.
- Confirmation that fulfillment live-send gates remain disabled.
- Manual QA record for saved-recipient reuse and return-address validation,
  using the switch runbook checklist.
- Rollback owner and rollback path to
  `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake`.
