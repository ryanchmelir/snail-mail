# Fulfillment Fake-Provider Paid-Letter Preflight Discovery Rerun - 2026-05-31

Status: blocked on missing fulfillment queue boundary.

This records the rerun after Platform deployed the staging release that
contains `snailmail-admin payments orders detail`. The new admin command is
available in staging, but no safe pending fake fulfillment submission exists to
inspect or submit.

No fake-provider worker command was run. No Lob command was run. Live sends
remained disabled, and worker loop mode remained disabled.

## Target

```text
Local worktree commit during rerun: 88f41dd
Fly app: snailmail-staging
Fly process group: api
Staging release version: v10
Staging image: registry.fly.io/snailmail-staging:deployment-01KSXQF9E25WSQTZEJPD65E38F
Staging deploy record: docs/staging-main-90a9774-deploy-2026-05-31.md
Reviewed staging deploy commit: 90a9774819035c487fd219fd05bcb287e4db1e72
```

The local worktree was fast-forwarded to current `main` before the rerun. The
staging release under test is the deployed v10 release recorded above.

## Health And Release

Commands:

```bash
curl -fsS https://snailmail-staging.fly.dev/healthz
flyctl status -a snailmail-staging
flyctl releases -a snailmail-staging --image
```

Observed:

```text
healthz: ok
api: version 10, iad, started, 1/1 checks passing
sshd: version 10, iad, started, 1/1 checks passing
latest release: v10 complete
image: registry.fly.io/snailmail-staging:deployment-01KSXQF9E25WSQTZEJPD65E38F
```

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

## Admin Detail Command Availability

Command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders help"'
```

Observed:

```text
usage:
  snailmail-admin payments orders detail [--order-id ID|--submission-id ID]
prints paid order, attempt, artifact, and fulfillment-submission metadata only; no addresses, letter body, checkout URL, or raw provider ids
```

The missing admin-command blocker from
`docs/fulfillment-fake-provider-paid-letter-preflight-discovery-2026-05-31.md`
is resolved for staging v10.

## Paid-State Consistency

Limited dry-run command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run --limit 25"'
```

Full dry-run command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments order-attempts backfill --dry-run"'
```

Both reported:

```text
mode: dry-run
payment_intents_scanned: 3
groups_scanned: 3
orders_existing: 3
orders_to_create: 0
orders_created: 0
orders_to_update: 0
orders_updated: 0
attempts_existing: 3
attempts_to_create: 0
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

This confirms the order/attempt rows are structurally consistent. It does not
create or queue fulfillment submissions.

## Fulfillment Queue Discovery

Read-only queue command:

```bash
flyctl ssh console -a snailmail-staging --process-group api \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin fulfillment submissions list --status pending,submission_unknown,retry_exhausted,failed --limit 50"'
```

Observed:

```text
no fulfillment submissions matched
```

## Result

The fake-provider paid-letter preflight remains unexecuted.

Stopped before:

- `payments orders detail --submission-id ...`;
- `fulfillment submissions inspect-provider`;
- any fake-provider worker command.

Reason: there is no pending fake fulfillment submission to inspect. Because
there is no target `fulfillment_submission_id`, the new paid order detail
command cannot tie a paid order to a fulfillment submission for this preflight.

## Required Next Step

Implement or exercise the approved app-layer queue boundary that creates one
fake-provider fulfillment submission for one paid staging order.

After exactly one due `pending` fake fulfillment submission exists, rerun the
discovery from
`docs/fulfillment-fake-provider-paid-letter-preflight-plan-2026-05-30.md`.
Only run the one-shot fake-provider worker if:

```text
fulfillment submissions list: exactly one due pending fake row
payments orders detail --submission-id ...:
  ready_for_fake_paid_preflight: true
  preflight_issue_count: 0
```

Keep `SNAILMAIL_FULFILLMENT_LIVE_SENDS=false` and
`SNAILMAIL_FULFILLMENT_WORKER_LOOP=false`.
