# Order Attempt Backfill Staging Dry-Run Blocker - 2026-05-30

## Requested Operation

Run the real staging dry-run checklist for:

```text
snailmail-admin payments order-attempts backfill --dry-run
```

Requirements from the rollout checklist:

- target the real staging Postgres database;
- capture a staging backup/snapshot ID before any apply decision;
- preserve the dry-run report for review; and
- do not run `--apply` or flip TUI/API/payment reads.

## Result

The real staging dry-run was not run because this worktree/session does not
have a real staging database target or a staging backup/snapshot ID available.

No `--apply` command was run. No TUI/API/payment read model was flipped.

## Discovery Performed

Checked the checkout worktree and local shell:

```text
git status --short --branch
env | rg 'SNAILMAIL|DATABASE_URL|FLY|SUPABASE|POSTGRES|PG'
find /Users/ryanchmelir/Documents/GitHub/snail-mail -maxdepth 4 \
  \( -name '.env' -o -name '.env.local' -o -name '.env.staging' \
     -o -name '*staging*' -o -name 'railway.toml' \
     -o -name 'render.yaml' -o -name 'fly.toml' -o -name 'supabase' \) -print
```

Findings:

- The active shell had no `SNAILMAIL_DATABASE_URL`, `DATABASE_URL`, Fly,
  Supabase, Postgres, or `PG*` staging connection variables.
- The only snail-mail env file found was
  `/Users/ryanchmelir/Documents/GitHub/snail-mail/.env.local`.
- That env file points at local Postgres:
  `postgres://***@localhost:54329/snailmail?sslmode=disable`.
- No `.env.staging`, `fly.toml`, Supabase config, Railway config, or Render
  config exists in the snail-mail repo tree.

Checked available provider CLIs:

```text
flyctl auth whoami
flyctl apps list
supabase projects list
```

Findings:

- Fly auth is present, but `flyctl apps list` returned no apps.
- Supabase auth/CLI is present, but `supabase projects list` returned no
  projects.
- No staging app, staging project, managed Postgres instance, backup list, or
  snapshot ID was discoverable from those CLIs.

## Missing Inputs

To run the requested staging dry-run, the checkout operator needs one of:

- a real staging `SNAILMAIL_DATABASE_URL` or `DATABASE_URL`;
- a documented command to run `snailmail-admin payments order-attempts
  backfill --dry-run` inside the staging environment;
- a Fly/Supabase/Railway/Render app or project name with access to the staging
  database; or
- a restored staging database snapshot exposed as a Postgres URL.

The report also needs a backup/snapshot ID captured before apply can be
considered. That ID was not available in this session.

The platform/release foundation and repeatable run-record template now live in:

```text
docs/staging-release-foundation.md
docs/staging-order-attempt-backfill-run-record-template.md
```

Those docs keep the dry-run path blocked on real staging inputs rather than
substituting local Postgres.

## Stop Condition

This is a stop-the-line staging operations blocker, not an application-code
blocker. Running the command against the local smoke-test database again would
not satisfy the assignment, because the previous accepted report already
covered local Postgres smoke data and explicitly was not approval for staging.

## Read-Model Guardrail

The runtime boundary remains unchanged:

- TUI payment status still reads legacy `payment_intents`.
- `/pay/{token}` still resolves through legacy checkout-link/payment-intent
  state.
- Stripe webhook ingestion still updates legacy rows and dual-writes
  order/attempt state.
- Fulfillment remains keyed to the existing legacy payment flow.
