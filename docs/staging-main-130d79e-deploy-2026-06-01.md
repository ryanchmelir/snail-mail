# Staging Main 130d79e Deploy - 2026-06-01

Status: current `main` commit `130d79e` deployed to `snailmail-staging`;
staging checks passed.

This report records the controlled staging deploy for the integrated address
cleanup: Lob US Verification test-mode fixtures use the correct request shape,
arbitrary real-looking addresses under a Lob `test_...` key remain
test-mode-unverifiable rather than real deliverability proof, and blocked or
unavailable Sender/Recipient address states keep the field editable. Do not add
secrets, invite codes, database URLs, raw Stripe Checkout URLs, provider object
IDs, checkout tokens, full addresses, or letter contents to this document.

## Target

```text
Fly app: snailmail-staging
Fly org: stamps.sh
Fly owner slug: stamps-sh
Region: iad
Source commit deployed: 130d79e929cc6d8026bb920c550021eaf9ba97e0
Config: deploy/fly/staging/fly.toml
```

No production resources were created or changed.

## Pre-Deploy Checks

```text
git diff --check: passed
flyctl config validate --strict --config deploy/fly/staging/fly.toml: passed
go test ./...: passed
go vet ./...: passed
```

The checked-in staging config still runs only the `api` and `sshd` process
groups. API remains the migration owner; `sshd` runs with
`SNAILMAIL_RUN_MIGRATIONS=false`.

Staging secret names present before deploy:

```text
SNAILMAIL_CHECKOUT_LINK_SECRET
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
SNAILMAIL_DATABASE_URL
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN
SNAILMAIL_INVITE_CODES
LOB_API_KEY
```

No secret values were printed, recorded, changed, or committed.

## Deploy

Command:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

Previous release:

```text
Release ID: jp1QZVeBBN01OTll6Na9aX2Ba
Release version: 22
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT1WR18ZGBWB8YG4FQ6E0BTA
Created: 2026-06-01T15:28:54Z
```

New release:

```text
Release ID: nRqjnzJmmaOq8HzPZBVpwZ9b7
Release version: 23
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KT1X9WVN7FTGCDXRFCA57RSM
Created: 2026-06-01T15:38:38Z
```

Machine status after deploy:

```text
api:  version 23, iad, started, 1/1 checks passing
sshd: version 23, iad, started, 1/1 checks passing
```

## Health And Runtime Evidence

API health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

SSHD ingress:

```text
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
```

Public SSH diagnostic without invite code:

```text
Connecting to snailmail-staging.fly.dev [137.66.13.150] port 23234.
Remote protocol version 2.0, remote software version Go
SSH key exchange completed
Authentications that can continue: publickey
Permission denied (publickey)
```

Runtime env from the API process, redacted by mode only:

```text
payment_read_model=order_attempt
payment_provider=stripe
address_provider=lob
fulfillment_provider=fake
fulfillment_enabled=false
live_sends=false
worker_loop=false
LOB_API_KEY_MODE=test
STRIPE_SECRET_KEY_MODE=test
LOB_API_BASE_URL=unset
```

## Lob Fixture Smoke

Command:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin address validations lob-test-fixtures --confirm-lob-test-mode"'
```

Observed redacted output:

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

```text
deliverable: succeeds as deliverable / auto_continue
missing unit: requires a correction choice
incorrect unit: requires a correction choice
undeliverable block match: blocks as undeliverable
arbitrary real-looking address: reports test-mode-unverifiable via provider_unavailable / lob_test_fixture_required
```

## Guardrails

```text
Production resources created: no
Production config changed: no
Provider secrets changed: no
Payment read model: order_attempt
Payment read-model production flip: no
Fulfillment enabled: no
Fulfillment worker loop enabled: no
Live Lob sends enabled: no
Backfill --apply: no
Secrets exposed: no
Live deliverability proof claimed from Lob test mode: no
```

## Handoff

Staging now runs current `main` commit `130d79e`, including the integrated Lob
fixture cleanup and blocked/unavailable address editability fix. The next
staging proof can proceed against the existing provider-test posture: Lob
address validation in test mode, Stripe test mode, payment reads on
`order_attempt`, fulfillment disabled, worker loop disabled, and live sends
disabled.
