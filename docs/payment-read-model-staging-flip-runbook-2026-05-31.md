# Payment Read-Model Staging Flip Runbook - 2026-05-31

Status: staging runtime flip proposal. This branch prepares the narrow config
change to serve Web Checkout payment reads from `MailOrder` / `PaymentAttempt`
in Fly staging. It does not deploy the change by itself.

## Scope

The only runtime behavior this slice prepares to change is the payment status
read model for the staging `api` and `sshd` process groups:

```toml
SNAILMAIL_PAYMENT_READ_MODEL = "order_attempt"
```

Legacy `payment_intents` remain the rollback read model and continue to be
written by checkout creation, retry, and Stripe webhook paths. This flip does
not change `/pay`, Stripe webhook handling, checkout creation, backfill apply
behavior, fulfillment, public web, account pages, or marketing surfaces.

## Required Evidence Before Deploy

Use the accepted staging shadow evidence as the baseline:

```text
docs/payment-read-shadow-audit-staging-report-2026-05-31.md
```

Accepted counts from that report:

```text
payment_intents_scanned: 3
users_scanned: 2
payment_views_compared: 3
latest_open_compared: 2
mismatches: 0
```

Before deploying the flip, capture a current backup and rerun the read-only
parity audit against the current release:

```bash
flyctl mpg backup create dzx6qo6mj6krjpv5 --type full
flyctl mpg backup list dzx6qo6mj6krjpv5 --json
```

Record the backup ID, release commit, Fly release ID, and image in the flip
report. Do not record database URLs, secrets, invite codes, checkout tokens, raw
Stripe URLs, addresses, or letter contents.

Limited parity:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity --limit 25"'
```

Full parity:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Stop if either report has `mismatches` greater than `0`.

## Deploy Command

Validate and deploy the checked-in staging config:

```bash
flyctl config validate --strict --config deploy/fly/staging/fly.toml
go test ./...
go vet ./...
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

The reviewed env setting must be visible in the deployed config for both
staging process groups:

```text
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
```

## Post-Deploy Verification

Check release health:

```bash
flyctl status -a snailmail-staging
curl -fsS https://snailmail-staging.fly.dev/healthz
```

Confirm the active runtime env from the API process group:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "printf \"payment_read_model=%s\n\" \"$SNAILMAIL_PAYMENT_READ_MODEL\""'
```

Expected output:

```text
payment_read_model=order_attempt
```

Confirm startup logs show the order/attempt reader:

```bash
flyctl logs -a snailmail-staging --no-tail | rg 'snail-mail (api )?payment read model: order_attempt'
```

Rerun limited and full parity after the deploy, using the same commands from
the pre-deploy section. Preserve the redacted output in:

```text
docs/payment-read-model-staging-flip-report-YYYY-MM-DD.md
```

Minimum report fields:

- reviewed git commit;
- Fly release ID and release version;
- Fly image;
- backup source and backup ID;
- active env confirmation;
- health check result;
- limited and full parity output;
- confirmation that no `--apply`, `/pay` change, or fulfillment action ran.

## Stop-The-Line Criteria

Stop the flip, keep or return to legacy reads, and preserve the report if any
of these occur:

- deploy, health check, or process check fails;
- `SNAILMAIL_PAYMENT_READ_MODEL` is not exactly `order_attempt` after deploy;
- startup logs do not show `payment read model: order_attempt`;
- limited or full parity exits nonzero;
- limited or full parity reports any mismatch;
- paid/open/failed/canceled/expired/retry/superseded/latest-open behavior
  differs from the accepted shadow report without review;
- a paid checkout exposes a provider redirect;
- a stale or superseded checkout link redirects to Stripe;
- Stripe webhook state and TUI/payment status diverge after webhook retry;
- any command would require `--apply`;
- any step would change `/pay` behavior, enable fulfillment, or start live
  sends.

## Rollback

Rollback is a config-only read-path rollback. Legacy payment rows remain
written throughout the flip.

Fast rollback patch:

```diff
-  SNAILMAIL_PAYMENT_READ_MODEL = "order_attempt"
+  SNAILMAIL_PAYMENT_READ_MODEL = "legacy"
```

Rollback deploy:

```bash
flyctl config validate --strict --config deploy/fly/staging/fly.toml
flyctl deploy \
  --config deploy/fly/staging/fly.toml \
  --app snailmail-staging \
  --strategy rolling
```

Rollback verification:

```bash
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "printf \"payment_read_model=%s\n\" \"${SNAILMAIL_PAYMENT_READ_MODEL:-legacy}\""'
curl -fsS https://snailmail-staging.fly.dev/healthz
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts parity"'
```

Preserve the mismatch or incident report that triggered rollback. Do not delete
order/attempt data, do not restore the database unless a separate data-loss
incident requires it, and do not run backfill `--apply` as part of rollback.

## Production Posture

This runbook is staging-only. Production or beta may flip only after a reviewed
staging flip report exists, rollback is proven, and the principal/product owner
approves the next environment explicitly.
