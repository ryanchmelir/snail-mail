# Staging Stripe Checkout/Webhook Proof Blocker - 2026-05-30

## Requested Operation

Run the real staging Stripe checkout/webhook proof through the SSH/TUI path:

```text
ssh -p 23234 invite-<redacted>@snailmail-staging.fly.dev
```

The proof must create a Stripe test checkout through the TUI, verify the
first-party `/pay/{token}` redirect, complete Stripe Checkout in test mode,
verify webhook-driven payment state, and preserve a redacted report.

## Result

The proof did not complete. The staging app is healthy and the private Fly
internal path reaches the SSH/TUI process, but the requested public SSH command
path closes before the SSH key exchange reaches the application.

No checkout token was generated. No Stripe Checkout Session was created. No
webhook proof was possible.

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

The invite secret value was read only after explicit operator instruction and is
not recorded in this repo report. No database URLs, provider secrets, checkout
tokens, raw provider URLs, full addresses, or letter contents are recorded here.

## Command Paths Tried

Requested public SSH path:

```text
ssh -p 23234 invite-<redacted>@snailmail-staging.fly.dev
```

Non-secret public SSH diagnostic:

```text
ssh -vv -p 23234 staging@snailmail-staging.fly.dev true
```

Observed result:

```text
Connection established.
Local version string SSH-2.0-OpenSSH_9.9
kex_exchange_identification: Connection closed by remote host
Connection closed by 66.241.124.253 port 23234
```

Private Fly internal diagnostic path:

```text
flyctl proxy 24234:23234 -a snailmail-staging
ssh -tt -i ~/.ssh/job-scraper-test -p 24234 staging@localhost
```

Observed result:

```text
The private proxy path reached the staging sshd process and rendered the TUI.
```

This proves the `sshd` process and TUI are alive inside Fly. It does not prove
the required public terminal entrypoint, because the public TCP path closes
before the SSH handshake reaches the app.

## Checkout Attempt Result

The TUI was reachable over the private Fly proxy, but no checkout was created
from this run. The run stopped before a payment could be generated, so there is
no first-party `/pay/<token>` URL, no Stripe redirect result, and no webhook
delivery result.

Redacted proof fields:

```text
Report date: 2026-05-30
Fly app: snailmail-staging
Fly org slug: stamps-sh
Reviewed release commit: 2616ecf
Fly release ID: p2xOXzMKKYnx1CznwjJPbGZZq
Backup/snapshot source: Fly Managed Postgres cluster snailmail-staging-pg
Backup/snapshot ID: backup_1780173421_b0b7edea69682a3e
SSH/TUI process group release: RGb7R06QQkobJSLAZV1meKb1z
Stripe endpoint: https://snailmail-staging.fly.dev/webhooks/stripe
Checkout token: none generated
TUI checkout result: blocked before checkout creation
Stripe redirect result: not run
Webhook delivery result: not run
TUI refresh result: not run
/pay post-payment result: not run
Apply run: no
Read-model flip: no
Secrets/database URLs in report: no
```

## Read-Only Consistency Check

Command path:

```text
flyctl ssh console -a snailmail-staging --process-group api --command '<redacted no-secret admin dry-run>'
```

Result:

```text
mode: dry-run
payment_intents_scanned: 0
groups_scanned: 0
orders_existing: 0
orders_to_create: 0
orders_created: 0
orders_to_update: 0
orders_updated: 0
attempts_existing: 0
attempts_to_create: 0
attempts_created: 0
attempts_to_update: 0
attempts_updated: 0
issues: 0
```

This matches the earlier staging backfill dry-run shape: no legacy payment rows
exist yet, and this proof run did not create any.

## Stop Conditions

This hit the proof plan stop conditions:

```text
The operator cannot connect through SSH with invite gating.
The proof could not create a checkout through the approved SSH/TUI entrypoint.
```

The app-local SSH/TUI service is available through Fly's private proxy. The
public staging SSH command path must be fixed, or Platform must explicitly
replace it with an owner-approved in-environment checkout command before the
Stripe/webhook proof can proceed.

## Next Safe Step

Coordinate with Platform to resolve the public TCP SSH path for
`snailmail-staging.fly.dev:23234`. The next proof should begin by confirming
that the public command reaches the app and shows a Wish/TUI SSH session in Fly
logs, then rerun `docs/staging-stripe-checkout-webhook-proof-plan.md`.

If Platform chooses not to expose the public SSH path for this proof, provide an
owner-approved in-environment command that creates a Stripe checkout through the
same app-layer checkout path as the TUI without adding a broad web/API checkout
creation surface.
