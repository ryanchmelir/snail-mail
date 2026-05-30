# Fulfillment Staging Alert Routing Smoke - 2026-05-30

Status: verified through integrated Platform path

This records the first fulfillment alert-routing check against Fly staging after
the staging environment became available. It did not enable fulfillment, did not
start a worker loop, and did not submit Lob mail.

## Environment

- Initial local branch/worktree commit checked before the blocker run: `091bae2`
- Fulfillment readiness update commit baseline after sync: `ce56277`
- Fly app: `snailmail-staging`
- Fly process group used: `api`
- Initial staging deployed commit recorded by provisioning: `9c21f4b`
- Platform alert-routing deployed commit: `0e1dfd4`
- Current staging image during verified smoke:
  `registry.fly.io/snailmail-staging:deployment-01KSX7W2N1W1VE02TEA50D3TZM`
- Public health endpoint: `https://snailmail-staging.fly.dev/healthz`

## Initial Blocker Check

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

## Initial Result

Alert delivery was not verified. Staging does not yet have a webhook target
configured for the fulfillment alert sink.

The staging safety posture is correct:

- fulfillment remains disabled;
- live sends remain disabled;
- worker loop remains disabled;
- no fulfillment submissions matched the operator list command.

## Platform Resolution

Platform configured the staging API as the first HTTPS webhook target:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=https://snailmail-staging.fly.dev/internal/fulfillment-alerts/staging-sink
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=<Fly secret>
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
```

The receiver is the integrated staging API path. It requires Bearer
authentication and logs alert metadata only; it does not write to Postgres,
call Lob, enable fulfillment, or start a worker.

Platform evidence recorded in `docs/fulfillment-alert-routing-decision.md`:

```text
fulfillment_alert_webhook_smoke=true
sink: webhook
url_host: snailmail-staging.fly.dev
token_configured: true
timeout_seconds: 5
```

Receiver log evidence:

```text
fulfillment alert webhook received owner=platform-staging-smoke source=admin_smoke code=fulfillment_alert_webhook_smoke severity=info count=1 consecutive_runs=1
```

Security/guardrail evidence:

```text
Unauthenticated POST to the staging target returned HTTP 401.
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
```

Fulfillment reran the staging-safe smoke after syncing to `main`:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false SNAILMAIL_FULFILLMENT_WORKER_LOOP=false ./snailmail-admin fulfillment alerts webhook-smoke --confirm-alert-smoke"'
```

Observed output:

```text
fulfillment_alert_webhook_smoke=true
sink: webhook
url_host: snailmail-staging.fly.dev
token_configured: true
timeout_seconds: 5
```

Fulfillment also rechecked guard/env posture without printing URL or token
values:

```text
SNAILMAIL_FULFILLMENT_ALERT_SINK=webhook
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL=set
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN=set
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
```

## Result

Staging webhook alert delivery is smoke-verified for the integrated Platform
path. This satisfies staging evidence for routed fulfillment alerts.

Live sends remain blocked. The exact-release preflight still must rerun the
routed-alert smoke against the release commit and target environment before any
live-send pilot approval.

## Historical Missing Target Config Request

Platform/operator needed to provide and configure a real HTTPS alert receiver
for staging:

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
