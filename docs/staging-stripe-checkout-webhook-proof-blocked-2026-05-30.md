# Staging Stripe Checkout/Webhook Proof Blocker - 2026-05-30

## Requested Operation

Run the real staging Stripe checkout/webhook proof through the SSH/TUI path:

```text
ssh -p 23234 invite-<code>@snailmail-staging.fly.dev
```

The proof must create a Stripe test checkout through the TUI, verify the
first-party `/pay/{token}` redirect, complete Stripe Checkout in test mode,
verify webhook-driven payment state, and preserve a redacted report.

## Result

The proof was not run because the owner-private invite SSH command was not
available in this session.

No `--apply` command was run. No payment read model was flipped. No `/pay`
runtime behavior was changed. Fulfillment and live sends remained disabled.

## Verified Staging Readiness

Fly app status:

```text
App: snailmail-staging
Owner: stamps-sh
Image: snailmail-staging:deployment-01KSX9FXE86SSTS29QEV3ECNES
api:  version 5, iad, started, 1/1 checks passing
sshd: version 5, iad, started, 1/1 checks passing
```

Current Fly release:

```text
Release ID: p2xOXzMKKYnx1CznwjJPbGZZq
Release version: 5
Status: complete
Image: registry.fly.io/snailmail-staging:deployment-01KSX9FXE86SSTS29QEV3ECNES
Created: 2026-05-30T20:43:33Z
```

Previously recorded staging SSH/TUI release and backup:

```text
SSH/TUI deploy commit: 2616ecf
SSH/TUI release ID: RGb7R06QQkobJSLAZV1meKb1z
Backup source: Fly Managed Postgres cluster snailmail-staging-pg
Backup ID: backup_1780173421_b0b7edea69682a3e
Backup status: completed
```

Health and reachability checks:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
nc -vz -w 10 snailmail-staging.fly.dev 23234: succeeded
```

Secret names checked without revealing values:

```text
SNAILMAIL_DATABASE_URL: deployed
SNAILMAIL_CHECKOUT_LINK_SECRET: deployed
STRIPE_SECRET_KEY: deployed
STRIPE_WEBHOOK_SECRET: deployed
SNAILMAIL_INVITE_CODES: deployed
```

No secret values, database URLs, invite codes, checkout tokens, raw provider
URLs, full addresses, or letter contents were printed.

## Discovery Performed

- Confirmed `docs/staging-stripe-checkout-webhook-proof-plan.md` is present on
  the current branch.
- Confirmed `deploy/fly/staging/fly.toml` now defines both `api` and `sshd`
  process groups.
- Confirmed `SNAILMAIL_REQUIRE_INVITE=true` is set for staging.
- Confirmed the local shell exposes no staging SSH command variable; the only
  matching shell variable was `SSH_AUTH_SOCK`.
- Confirmed local SSH config has no staging host alias.
- Did not attempt to read the Fly secret value for `SNAILMAIL_INVITE_CODES`.

## Stop Condition

This hit the proof plan stop condition:

```text
The operator cannot connect through SSH with invite gating.
```

The staging platform is ready by process, health, and secret-name checks. The
remaining input is the owner-private SSH command or equivalent secure access
path made available to this session without recording the invite value.

## Next Safe Step

Provide the private SSH command through an owner-approved private channel
available to the operator session, then rerun the proof from
`docs/staging-stripe-checkout-webhook-proof-plan.md`.

The eventual proof report should include:

```text
Fly app: snailmail-staging
Fly org slug: stamps-sh
Current Fly release ID: p2xOXzMKKYnx1CznwjJPbGZZq
Backup ID: backup_1780173421_b0b7edea69682a3e
SSH command path: ssh -p 23234 invite-<redacted>@snailmail-staging.fly.dev
Apply run: no
Read-model flip: no
Secrets exposed: no
```
