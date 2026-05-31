# Staging Provider-Test Posture - 2026-05-31

Status: coordination note, now superseded for the address-provider switch by
`docs/staging-main-5a9f1ca-lob-stripe-deploy-2026-05-31.md`.

This document prepared the staging provider-test slice; it did not change
production, enable live sends, or switch address validation by itself. Platform
has since deployed staging with `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob`,
`LOB_API_KEY_MODE=test`, and `LOB_API_BASE_URL=unset`.

## Current Posture

- Local and unit tests should keep fake providers for deterministic, cheap, and
  offline coverage.
- Fly staging should use real provider test credentials where available:
  Stripe test mode is active, and the Lob test key is present as a Fly secret.
- Staging payment reads are already flipped to `order_attempt`.
- Staging fulfillment remains disabled, the worker loop remains disabled, and
  live sends remain disabled.
- Staging address validation is now `lob`; rollback remains config-only back to
  `fake` if Address or Platform stop the line.

## Next Address Switch Path

Historical switch path, retained for rollback/audit context. Coordinate with
Address before changing this line in `deploy/fly/staging/fly.toml`:

```diff
-  SNAILMAIL_ADDRESS_VALIDATION_PROVIDER = "fake"
+  SNAILMAIL_ADDRESS_VALIDATION_PROVIDER = "lob"
```

Required preflight before the staging switch:

- Confirm the exact release commit to deploy.
- Confirm `LOB_API_KEY` is deployed and reports test mode from the running API
  process without printing the value.
- Confirm `LOB_API_BASE_URL` is unset for real Lob staging.
- Confirm `SNAILMAIL_FULFILLMENT_ENABLED=false`.
- Confirm `SNAILMAIL_FULFILLMENT_WORKER_LOOP=false`.
- Confirm `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false`.
- Run `go test ./...` and `go vet ./...`.
- Run the Address-owned manual QA and usage baseline from
  `docs/lob-address-validation-switch-runbook-2026-05-30.md`.

Deploy command after approval:

```bash
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

Post-deploy verification:

```bash
curl -fsS https://snailmail-staging.fly.dev/healthz
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "printf \"address_provider=%s\n\" \"$SNAILMAIL_ADDRESS_VALIDATION_PROVIDER\"; case \"${LOB_API_KEY:-}\" in test_*) echo LOB_API_KEY_MODE=test;; live_*) echo LOB_API_KEY_MODE=live; exit 1;; \"\") echo LOB_API_KEY_MODE=missing; exit 1;; *) echo LOB_API_KEY_MODE=unknown; exit 1;; esac; printf \"fulfillment_enabled=%s\nworker_loop=%s\nlive_sends=%s\n\" \"$SNAILMAIL_FULFILLMENT_ENABLED\" \"$SNAILMAIL_FULFILLMENT_WORKER_LOOP\" \"$SNAILMAIL_FULFILLMENT_LIVE_SENDS\""'
```

Expected:

```text
address_provider=lob
LOB_API_KEY_MODE=test
fulfillment_enabled=false
worker_loop=false
live_sends=false
```

Rollback is config-only:

```diff
-  SNAILMAIL_ADDRESS_VALIDATION_PROVIDER = "lob"
+  SNAILMAIL_ADDRESS_VALIDATION_PROVIDER = "fake"
```

Then redeploy staging with the same Fly deploy command. Do not delete stored
validation snapshots during rollback.

## Non-Goals

- No production provider switch.
- No live Lob sends.
- No fulfillment enablement.
- No worker loop.
- No autocomplete provider enablement.
- No secret values in docs, chat, logs, screenshots, or commits.
