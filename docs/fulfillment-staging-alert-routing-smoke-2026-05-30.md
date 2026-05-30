# Fulfillment Staging Alert Routing Smoke - 2026-05-30

Status: blocked on webhook target configuration

This records the first fulfillment alert-routing check against Fly staging after
the staging environment became available. It did not enable fulfillment, did not
start a worker loop, and did not submit Lob mail.

## Environment

- Local branch/worktree commit checked before the run: `091bae2`
- Fly app: `snailmail-staging`
- Fly process group used: `api`
- Staging deployed commit recorded by provisioning: `9c21f4b`
- Staging image: `registry.fly.io/snailmail-staging:deployment-01KSX54ATS86ZAFQAXZSGEF2DV`
- Public health endpoint: `https://snailmail-staging.fly.dev/healthz`

## Commands Run

Read-only fulfillment queue check:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 50"'
```

Observed result:

```text
no fulfillment submissions matched
```

Guard and alert-target presence check, with URL/token values intentionally not
printed:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "for k in SNAILMAIL_FULFILLMENT_ALERT_SINK SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS SNAILMAIL_FULFILLMENT_ENABLED SNAILMAIL_FULFILLMENT_LIVE_SENDS SNAILMAIL_FULFILLMENT_WORKER_LOOP; do if printenv \"$k\" >/dev/null 2>&1; then case \"$k\" in *TOKEN*|*URL*) echo \"$k=set\" ;; *) printf \"%s=%s\n\" \"$k\" \"$(printenv \"$k\")\" ;; esac; else echo \"$k=missing\"; fi; done"'
```

Observed result:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=missing
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=missing
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=missing
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=missing
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
```

## Result

Alert delivery was not verified. Staging does not yet have a webhook target
configured for the fulfillment alert sink.

The staging safety posture is correct:

- fulfillment remains disabled;
- live sends remain disabled;
- worker loop remains disabled;
- no fulfillment submissions matched the operator list command.

## Missing Target Config Request

Platform/operator needs to provide and configure a real HTTPS alert receiver for
staging:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=https://...
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=<optional bearer token>
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
```

Set URL/token values only as Fly secrets or in the approved operator secret
store. Do not commit or paste secret values into run records.

Suggested Fly shape after the target exists:

```bash
flyctl secrets set -a snailmail-staging --stage \
  SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook \
  SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL="<https-alert-target>" \
  SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN="<optional-token>" \
  SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5

flyctl secrets deploy -a snailmail-staging
```

After deployment, run a staging-safe alert smoke command from the API Machine
with:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
```

Do not start the worker loop or submit live Lob mail as part of alert-routing
verification.
