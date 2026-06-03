# Production Environment Plan

Date: 2026-05-30
Status: planning only; no production resources created.

This plan prepares the first production environment from the proven Fly staging
topology. It does not approve provisioning, public cutover, live fulfillment,
worker-loop enablement, payment read-model flips, or live Lob sends.

Detailed pre-cutover operator preparation now lives in
`docs/production-precutover-readiness-runbook-2026-06-01.md`. Use that runbook
for the production provisioning run record, central log export path,
non-production restore drill, SSH host-key recording, and Stripe webhook setup
before any owner-approved production execution.
The initial production Fly config proposal is
`deploy/fly/production/fly.toml`; it is not deployed until owner approval.

## Production Decision

Use the accepted full-Fly launch path:

```text
Fly compute: yes
Fly Managed Postgres: yes
Primary region: iad
Production domain: stamps.sh
Production app: snailmail-production
Production MPG cluster: snailmail-production-pg
Database secret name: SNAILMAIL_DATABASE_URL
```

Keep production as the production-sized sibling of staging, not a new provider
experiment. Staging proved the critical shape:

- public HTTPS API on Fly;
- public raw SSH/TCP on Fly with a dedicated IPv4;
- Fly Managed Postgres attached as `SNAILMAIL_DATABASE_URL`;
- Stripe webhook delivery to the API;
- invite-gated Stripe test-mode payment flow;
- Lob-backed address validation and live fulfillment worker path.

Do not create these resources until the owner explicitly approves production
provisioning:

```text
flyctl apps create
flyctl mpg create
flyctl mpg attach
flyctl deploy
flyctl ips allocate-v4
flyctl certs add
DNS record changes for stamps.sh
provider webhook endpoint creation for production
provider live-mode secret updates
```

## Fly App And Process Plan

Accepted production values to use when provisioning is approved:

```bash
export FLY_ORG="stamps.sh"
export FLY_REGION="iad"
export FLY_APP="snailmail-production"
export FLY_MPG_NAME="snailmail-production-pg"
export SNAILMAIL_PUBLIC_BASE_URL="https://stamps.sh"
```

Process groups:

```text
api    -> /app/snailmail-api
sshd   -> /app/snailmail-sshd
worker -> /app/snailmail-worker
admin  -> /app/snailmail-admin, one-shot only through flyctl ssh console
```

Initial production process posture:

```text
api Machines: 1 always-on shared-cpu-1x 256MB in iad
sshd Machines: 1 always-on shared-cpu-1x 256MB in iad
worker Machines: 1 always-on shared-cpu-1x 256MB in iad
admin Machines: 0
```

This is intentionally the smallest production lane that can exercise the real
product end to end. It is enough to prove the public web, SSH/TUI, Stripe
checkout, webhook path, address validation, and live Lob fulfillment with real
production domains. It is not a high-availability launch posture.

Production env defaults:

```text
SNAILMAIL_ENV=production
SNAILMAIL_STORAGE=postgres
SNAILMAIL_MIGRATIONS_DIR=/app/migrations
SNAILMAIL_PUBLIC_BASE_URL=https://stamps.sh
SNAILMAIL_API_HOST=0.0.0.0
SNAILMAIL_API_PORT=23235
SNAILMAIL_HOST=0.0.0.0
SNAILMAIL_PORT=23234
SNAILMAIL_REQUIRE_INVITE=true
SNAILMAIL_PAYMENT_PROVIDER=stripe
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
SNAILMAIL_FULFILLMENT_PROVIDER=lob
SNAILMAIL_FULFILLMENT_ENABLED=true
SNAILMAIL_FULFILLMENT_LIVE_SENDS=true
SNAILMAIL_FULFILLMENT_WORKER_LOOP=true
SNAILMAIL_FULFILLMENT_WORKER_OWNER=production-lob-worker
SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS=60
SNAILMAIL_FULFILLMENT_ALERT_SINK=log
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS=5
```

Migration owner:

- The first production cutover should use one API Machine as the only migration
  owner, matching staging.
- Keep `sshd` with `SNAILMAIL_RUN_MIGRATIONS=false`.
- Do not scale `api` above one Machine until a separate migration-job or
  one-shot migration owner exists. Running multiple startup migration owners is
  unnecessary launch risk.

SSH host-key posture:

- Initial pilot may reuse the staging-proven single `sshd` Machine with
  `persist_rootfs = "always"`.
- Record the production SSH host-key fingerprint during cutover.
- Do not scale `sshd` beyond one Machine and do not replace the Machine during
  launch unless the host-key change is deliberate and communicated.
- Before a broader launch, implement a stronger host-key story: Fly Volume for
  `/app/.ssh`, or a code-supported secret-managed host key. The current code
  only supports Wish's `.ssh/snailmail_ed25519` file path.

Production proof operating rule:

```text
The owner may use production to send real Lob letters while the invite gate is
enabled and Stripe remains in test mode. AI agents and engineers must use
staging for testing and must not create production orders during the private
proof window.
```

Fulfillment live sends are part of the production proof posture. The remaining
payment restriction is Stripe test mode until the owner approves switching to a
live Stripe secret.

## Postgres Plan

Production database:

```text
Cluster name: snailmail-production-pg
Provider: Fly Managed Postgres
Region: iad
Plan: Basic
Postgres major version: 16
Initial storage: 10GB
App attachment secret: SNAILMAIL_DATABASE_URL
```

Prepared commands, not to run without owner approval:

```bash
flyctl mpg create \
  --name "$FLY_MPG_NAME" \
  --org "$FLY_ORG" \
  --region "$FLY_REGION" \
  --plan Basic \
  --pg-major-version 16 \
  --volume-size 10

flyctl mpg list --org "$FLY_ORG" --json
export FLY_MPG_CLUSTER_ID="<cluster-id-for-snailmail-production-pg>"

flyctl mpg attach "$FLY_MPG_CLUSTER_ID" \
  -a "$FLY_APP" \
  --variable-name SNAILMAIL_DATABASE_URL
```

`flyctl mpg attach` sets the database URL as a Fly secret. Do not print,
copy, screenshot, or commit the database URL.

Do not point production app processes at staging Postgres, and do not point
staging or local commands at production Postgres.

## Production DNS Plan

Desired user-facing endpoints:

```text
HTTPS: https://stamps.sh
HTTPS www alias: https://www.stamps.sh
SSH/TUI: ssh -tt -p 23234 invite-<redacted>@stamps.sh
Optional SSH alias: ssh -tt -p 23234 invite-<redacted>@ssh.stamps.sh
Stripe webhook: https://stamps.sh/webhooks/stripe
Future Lob webhook: https://stamps.sh/webhooks/lob
```

Provisioning order after owner approval:

```bash
flyctl apps create "$FLY_APP" --org "$FLY_ORG"
flyctl ips allocate-v4 -a "$FLY_APP"
flyctl ips list -a "$FLY_APP"
```

Use a dedicated IPv4 for production because raw SSH/TCP on port `23234` cannot
use Fly's shared IPv4/TLS-handler path.

Add Fly certificates:

```bash
flyctl certs add stamps.sh -a "$FLY_APP"
flyctl certs add www.stamps.sh -a "$FLY_APP"
flyctl certs add ssh.stamps.sh -a "$FLY_APP"
flyctl certs check stamps.sh -a "$FLY_APP"
flyctl certs check www.stamps.sh -a "$FLY_APP"
flyctl certs check ssh.stamps.sh -a "$FLY_APP"
```

DNS records to set at the DNS provider after Fly shows the production app IPs:

```text
stamps.sh      A      <production-dedicated-ipv4>
stamps.sh      AAAA   <production-dedicated-ipv6>
www.stamps.sh  CNAME  <production Fly-provided DNS target, or A/AAAA to app IPs>
ssh.stamps.sh  CNAME  <production Fly-provided DNS target, or A/AAAA to app IPs>
```

Use the exact DNS instructions emitted by `flyctl certs add` or the Fly
dashboard. For apex `stamps.sh`, prefer A/AAAA records unless the DNS provider
has an owner-approved ALIAS/ANAME/CNAME-flattening feature.

Do not change DNS until:

- the production app is deployed and healthy on its `.fly.dev` hostname;
- the dedicated IPv4 raw SSH proof passes against the production app;
- `curl -fsS https://stamps.sh/healthz` can be expected to work after DNS
  convergence;
- Stripe and Lob provider endpoints are ready for the selected launch mode.

## HTTPS And SSH Routing

HTTPS routes on `stamps.sh`:

```text
GET  /healthz
GET  /pay/{token}
GET  /pay/{token}/success
GET  /pay/{token}/cancel
POST /webhooks/stripe
POST /webhooks/lob, only when Lob webhooks are configured
POST /internal/fulfillment-alerts/staging-sink should not be used as a
     production alert target
```

SSH route:

```text
Public TCP port: 23234
Internal port: 23234
Process group: sshd
Binary: /app/snailmail-sshd
Invite gate: required for initial production pilot
```

Keep port `23234` for the initial production lane because it is the path proven
in staging. Do not move to public port `22` without a separate Fly/networking
validation slice.

## Required Secrets By Name

Set values only through Fly secrets or an owner-approved secret manager. This
list intentionally contains names only.

Core:

```text
SNAILMAIL_DATABASE_URL
SNAILMAIL_CHECKOUT_LINK_SECRET
SNAILMAIL_INVITE_CODES
```

Stripe:

```text
STRIPE_SECRET_KEY
STRIPE_WEBHOOK_SECRET
```

Fulfillment alerts, required only after a production webhook alert target is
approved:

```text
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL
SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN
```

Lob and return address, deferred until fulfillment approval:

```text
LOB_API_KEY
LOB_WEBHOOK_SECRET
SNAILMAIL_RETURN_NAME
SNAILMAIL_RETURN_ADDRESS
```

Optional provider/config values if the owner stores them as secrets rather than
checked-in env:

```text
LOB_API_BASE_URL
STRIPE_CHECKOUT_SUCCESS_URL
STRIPE_CHECKOUT_CANCEL_URL
```

Mode requirements:

- Production Stripe mode must be explicitly approved before setting a live
  `STRIPE_SECRET_KEY`.
- If production starts with a private, invite-gated test-mode smoke, use test
  Stripe keys and a matching test-mode webhook endpoint.
- Keep `SNAILMAIL_FULFILLMENT_ALERT_SINK=log` until the owner approves a real
  production webhook alert target. Do not reuse the staging internal alert sink.
- Lob live credentials and `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true` are approved
  for production because production is the real mail-sending environment. The
  private proof remains invite-gated and Stripe stays test-mode until the owner
  approves public launch payment mode.

## Backup And Restore Posture

Baseline:

- Use Fly Managed Postgres, not unmanaged Fly Postgres.
- Keep production and staging on separate MPG clusters.
- Capture a full production MPG backup before any migration, provider cutover,
  read-model flip, fulfillment enablement, or live-send approval.
- Record backup IDs in the production run record, not in chat-only handoff.
- Practice a restore from production backup into a non-production validation
  cluster before broad launch.

Prepared commands:

```bash
flyctl mpg backup create "$FLY_MPG_CLUSTER_ID" --type full
flyctl mpg backup list "$FLY_MPG_CLUSTER_ID" --json
export FLY_MPG_BACKUP_ID="<backup-id-from-list-output>"
```

Restore drill posture:

```text
Restore target: temporary non-production MPG cluster
Restore source: production backup ID
Validation: app/admin can connect, migrations table is present, redacted row
counts match expectations, no mail sends or provider writes are performed
Cleanup: temporary restore cluster deleted only after validation evidence is
recorded
```

For the invite-gated owner proof, record a fresh production backup before
cutover. Complete the non-production restore drill before removing the invite
gate for public launch.

## Log Retention Posture

Minimum production pilot:

- App logs go to stdout/stderr and are visible through Fly log tail/search.
- Operators preserve redacted run records in `docs/` for irreversible-flow
  evidence.
- Logs must not include secrets, database URLs, raw Stripe Checkout URLs, full
  invite codes, full addresses, or letter bodies.

Before broad public launch or live-send pilot:

- Choose an external log sink and retention period.
- Deploy Fly Log Shipper or an equivalent owner-approved log export path.
- Scope the shipper to production app logs and any future production worker
  logs.
- Recommended starting retention target: 30 days for production application
  logs, with longer retention only if product/legal approves the data posture.

Do not treat Fly live log tail as long-term retention. Fly's docs present Log
Shipper as the path when logs need to be exported to an external service.

## Launch Operations Gate

Use `docs/product-architecture-direction.md` as the source of truth for the
Launch Operations / Trust checklist. The production proof must not skip these
operational gates:

- A support inbox exists and an owner/operator is assigned for the proof window.
- `support@stamps.sh` receipt/reply plus owner and backup-owner access are
  verified by external test email and reply, not just DNS/MX records.
- Public support/FAQ/privacy/terms copy has been checked for production launch
  truth, support readiness, and legal/policy fit.
- The private proof is a real production mail send with Stripe still in test
  mode. Public marketing pages describe the production product and should not
  carry staging-only proof-mode disclaimers.
- Launch-day support first-response templates and operator checklist are
  accepted by the owner.
- Support can inspect redacted order/payment/artifact/fulfillment state without
  recording letter bodies, full addresses, checkout tokens, invite codes, raw
  provider IDs, or raw provider URLs in shared notes.
- Better Stack Logs via Fly Log Shipper and Better Stack Uptime monitors are
  provisioned, or an owner-approved equivalent is recorded before launch.
- Owner dashboard access is verified for Fly, Stripe, Lob, DNS, GitHub, central
  logs, uptime checks, support inbox/tool, and incident channel before public
  launch.
- Private production proof is owner-approved with the invite gate on and Stripe
  test mode. Public launch still requires the listed launch-day surfaces and
  operational access to be green or explicitly owner-accepted.

## Cost Estimate

Pricing checked on 2026-05-30 against Fly docs. These are baseline
infrastructure estimates only. They exclude Stripe fees, Lob postage/API costs,
public egress, support plans, external log storage, incident tooling, extra
regions, extra Machines, and future worker/live-send capacity.

Current staging baseline:

```text
API Machine, shared-cpu-1x 256MB in iad:        $1.94/month
SSH Machine, shared-cpu-1x 256MB in iad:        $1.94/month
Managed Postgres Basic plan:                   $38.00/month
Managed Postgres storage, 10GB at $0.28/GB:    $2.80/month
Dedicated IPv4 for raw SSH/TCP:                 $2.00/month
------------------------------------------------------------
Estimated staging baseline:                    $46.68/month
```

Proposed production baseline:

```text
API Machine, shared-cpu-1x 256MB in iad:        $1.94/month
SSH Machine, shared-cpu-1x 256MB in iad:        $1.94/month
Managed Postgres Basic plan:                   $38.00/month
Managed Postgres storage, 10GB at $0.28/GB:    $2.80/month
Dedicated IPv4 for raw SSH/TCP:                 $2.00/month
------------------------------------------------------------
Estimated production baseline:                 $46.68/month
```

Combined production plus staging baseline:

```text
Staging baseline:                               $46.68/month
Production baseline:                            $46.68/month
------------------------------------------------------------
Estimated combined baseline:                    $93.36/month
```

Likely add-ons:

```text
Additional always-on shared-cpu-1x 256MB Machine in iad: +$1.94/month
Worker Machine when explicitly approved:                  +$1.94/month
Single-host Fly certificate if outside free allowance:     +$0.10/month
Wildcard Fly certificate if used:                          +$1.00/month
Extra MPG storage:                                         +$0.28/GB/month
External log retention:                                    provider-specific
```

Fly currently notes that every app receives shared IPv4 and unlimited Anycast
IPv6, but dedicated IPv4 addresses are billed monthly. Custom single-host
certificates have a small monthly price, with the first ten single-hostname
certificates free per organization.

## Cutover Checklist

This checklist is the safe order of operations after owner approval. Stop at
the first failed step and preserve a redacted blocker report.

1. Confirm launch mode.

   ```text
   Stripe mode: test mode for owner proof; live mode only after owner approval
   Fulfillment provider: lob
   Fulfillment enabled: true
   Fulfillment live sends: true
   Worker loop: true
   Invite gate: true
   ```

2. Confirm reviewed commit.

   Record the git SHA, image tag, intended Fly app, intended DB cluster, and
   intended domain before provisioning.

3. Provision Fly app and MPG.

   Create `snailmail-production`, create `snailmail-production-pg`, attach MPG
   as `SNAILMAIL_DATABASE_URL`, and do not print the database URL.

4. Set production secrets by name.

   Set only owner-approved values. Confirm `STRIPE_SECRET_KEY` mode matches the
   launch mode. Do not set live Lob send capability.

5. Deploy API and SSH only.

   Run the deploy with `api` and `sshd` process groups. Confirm no `worker`
   Machine exists or the worker count is zero.

6. Verify app health on `.fly.dev`.

   ```bash
   curl -fsS "https://$FLY_APP.fly.dev/healthz"
   flyctl status -a "$FLY_APP"
   ```

7. Allocate and verify dedicated IPv4.

   Use `flyctl ips allocate-v4 -a "$FLY_APP"`, remove shared IPv4 if needed so
   the hostname routes raw SSH/TCP to the dedicated IPv4, and verify public SSH
   reaches the Go/Wish server before expected auth rejection.

8. Add certificates and DNS.

   Add Fly certs for `stamps.sh`, `www.stamps.sh`, and optionally
   `ssh.stamps.sh`. Set DNS records from Fly's exact instructions. Wait for
   `flyctl certs check` and DNS convergence.

9. Configure provider webhooks.

   Configure Stripe endpoint for `https://stamps.sh/webhooks/stripe` in the
   selected Stripe mode and update `STRIPE_WEBHOOK_SECRET` to that endpoint's
   signing secret. Do not configure live Lob webhooks unless fulfillment
   approval includes it.

10. Configure Stripe Dashboard branding.

   In Stripe Business Branding, set the public business name to `stamps.sh`,
   website to `https://stamps.sh`, support email to `support@stamps.sh`, brand
   color to `#050505`, and accent color to `#e5483e`. Upload
   `internal/web/assets/stripe-icon.png` as the square icon. Do not upload a
   separate horizontal logo unless a clean owner-approved wordmark asset exists.
   Send a test receipt and preview Checkout before production proof.

11. Capture production backup.

   Capture a full MPG backup and record the backup ID before the first
   production checkout proof.

12. Run production private proof.

   With invite gating enabled, create a fresh synthetic checkout through SSH/TUI
   using non-sensitive synthetic content. Verify `/pay`, Stripe return,
   webhooks, TUI refresh, and no-store paid page behavior. Do not run
   `--apply` and do not flip read models.

13. Run read-only consistency checks.

   Run the order/attempt backfill `--dry-run` only. Confirm zero issues and
   preserve redacted counts.

14. Decide cutover.

   Product/principal must decide whether to open production beyond the invite
   gate. Do not open public access if fulfillment/live-send posture is still
   incompatible with charging real customers for mail.

14. Keep rollback simple.

   Rollback levers are DNS removal, Fly app scale-down, Stripe webhook disable,
   Stripe key removal, invite-code rotation, and restoring from recorded MPG
   backup. Do not delete production backup sources during rollback.

## Sources

- Fly Resource Pricing: https://fly.io/docs/about/pricing/
- Fly Managed Postgres: https://fly.io/docs/mpg/
- Fly Public Network Services: https://fly.io/docs/networking/services/
- Fly Custom Domains: https://fly.io/docs/networking/custom-domain/
- Fly Production Checklist: https://fly.io/docs/apps/going-to-production/
- Fly Log Export: https://fly.io/docs/monitoring/exporting-logs/
