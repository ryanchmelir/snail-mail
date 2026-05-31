# Fulfillment Fake-Provider Paid-Letter Preflight Discovery - 2026-05-31

Status: blocked before queue inspection.

This records the first Fulfillment attempt to run the exact-release
fake-provider paid-letter preflight discovery after the read-only paid order
detail command was accepted into `main`.

No fake-provider worker command was run. No Lob command was run. Live sends
remained disabled, and worker loop mode remained disabled.

## Target

```text
Local worktree commit: 90a9774
Fly app: snailmail-staging
Fly process group: api
```

Staging health and status were reachable:

```bash
curl -fsS https://snailmail-staging.fly.dev/healthz
flyctl status -a snailmail-staging
```

Observed:

```text
healthz: ok
api: version 9, iad, started, 1/1 checks passing
sshd: version 9, iad, started, 1/1 checks passing
image: registry.fly.io/snailmail-staging:deployment-01KSXK9M1HJMWJV1CH5M3E0BED
```

The latest release list showed the same version/image:

```bash
flyctl releases -a snailmail-staging --image
```

Observed latest release:

```text
v9 complete registry.fly.io/snailmail-staging:deployment-01KSXK9M1HJMWJV1CH5M3E0BED
```

The checked-in staging deploy record
`docs/staging-main-deploy-update-2026-05-30.md` maps that image to reviewed
main commit `9aeb868ec9951527148f4e28e977ccca7b519d2c`, not the current local
`main` commit `90a9774`.

## Guardrails Checked

Runtime guardrails were checked without printing secrets:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "for k in SNAILMAIL_FULFILLMENT_ENABLED SNAILMAIL_FULFILLMENT_LIVE_SENDS SNAILMAIL_FULFILLMENT_WORKER_LOOP SNAILMAIL_FULFILLMENT_PROVIDER SNAILMAIL_PAYMENT_PROVIDER SNAILMAIL_ADDRESS_VALIDATION_PROVIDER; do if printenv \"$k\" >/dev/null 2>&1; then printf \"%s=%s\n\" \"$k\" \"$(printenv \"$k\")\"; else echo \"$k=missing\"; fi; done"'
```

Observed:

```text
SNAILMAIL_FULFILLMENT_ENABLED=false
SNAILMAIL_FULFILLMENT_LIVE_SENDS=false
SNAILMAIL_FULFILLMENT_WORKER_LOOP=false
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_PAYMENT_PROVIDER=stripe
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake
```

The staging safety posture was correct.

## Blocking Check

Before queue discovery, Fulfillment checked whether the staging admin binary
contained the required read-only detail command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders help"'
```

Observed:

```text
usage:
  snailmail-admin payments order-attempts backfill [--dry-run|--apply] [--limit N]
error: unknown payments command "orders"
```

This proves staging does not yet contain the accepted
`snailmail-admin payments orders detail` command required by the fake-provider
paid-letter preflight plan.

## Result

The exact-release preflight discovery was not executed.

Stopped before:

- `payments order-attempts backfill --dry-run`;
- `fulfillment submissions list`;
- `payments orders detail --submission-id ...`;
- `fulfillment submissions inspect-provider`;
- any fake-provider worker command.

No conclusion was reached about whether staging has zero, one, or multiple
pending fake fulfillment submissions. The missing boundary is currently the
staging deploy/admin-command boundary, not yet the fulfillment queue boundary.

## Required Next Step

Platform must deploy current `main` containing
`snailmail-admin payments orders detail` to `snailmail-staging`.

After that deploy, rerun the fake-provider paid-letter preflight discovery from
`docs/fulfillment-fake-provider-paid-letter-preflight-plan-2026-05-30.md`.
Only run the one-shot fake-provider worker if discovery finds exactly one safe
due `pending` fake submission and `payments orders detail --submission-id ...`
reports:

```text
ready_for_fake_paid_preflight: true
preflight_issue_count: 0
```

Keep `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false` and
`SNAILMAIL_FULFILLMENT_WORKER_LOOP=false`.
