# Production Observability And Owner Access Proof - 2026-06-02

Status: production observability and owner-access proof prepared; owner-side
access checks and external service setup are still required before launch.

This record turns the Launch Operations / Trust checklist into concrete
operator evidence. It does not approve public launch, live sends, production
provisioning, or DNS cutover.

Do not add secrets, database URLs, raw provider IDs, raw Stripe Checkout URLs,
checkout tokens, invite codes, full addresses, letter contents, or support
ticket contents to this document.

## Scope And Non-Actions

Completed in this slice:

```text
Source commit reviewed: 76945a12e87a188e6db6145e606cbcad8fbcbe3d
Fly org observed: stamps.sh / stamps-sh
Production app created: no
Production DNS changed: no
Production secrets changed: no
Provider secrets changed: no
Central log app deployed: no
Uptime monitors created: no
Support inbox accessed: no
```

Fly org observation on 2026-06-02:

```text
flyctl orgs list shows stamps.sh with slug stamps-sh.
flyctl apps list --org stamps-sh shows snailmail-staging and the remote builder.
snailmail-production is not present.
snailmail-production-log-shipper is not present.
```

## Support Receipt And Reply Proof

Result: not verified by Platform in this repo run.

Non-invasive DNS evidence on 2026-06-02:

```text
stamps.sh MX: fwd1.porkbun.com, fwd2.porkbun.com
stamps.sh SPF: includes _spf.porkbun.com
www.stamps.sh CNAME: pixie.porkbun.com
ssh.stamps.sh CNAME: pixie.porkbun.com
```

Interpretation:

- Domain-level mail forwarding exists.
- This does not prove `support@stamps.sh` exists, receives external mail, can
  reply as the approved support identity, or has owner and backup-owner access.
- Current `www` and `ssh` records still point at Porkbun-hosted targets, not a
  production Fly app. Do not change them without an explicit DNS/cutover slice.

Exact owner action required:

1. From an external mailbox, send a test email to `support@stamps.sh`.
2. Confirm it arrives in the owner-approved support inbox or helpdesk.
3. Reply from the approved `support@stamps.sh` identity.
4. Confirm the external sender receives that reply.
5. Confirm the backup owner can access the same inbox/tool with MFA where
   available.
6. Record only this redacted evidence:

```text
support_inbox_tool:
owner:
backup_owner:
mfa_or_2fa_enabled:
test_sent_at:
test_received_at:
reply_sent_at:
reply_received_at:
result: pass|blocked
missing_action_if_blocked:
```

Do not paste test message contents if they contain private data.

## Owner Access Matrix

Each access proof must be performed by the owner and backup owner using their
own accounts. Do not share credentials or paste screenshots containing secrets,
raw customer/provider IDs, full addresses, payment links, invite codes, or
letter content.

| Surface | Current evidence | Owner check required | Backup-owner check required | Status |
| --- | --- | --- | --- | --- |
| Fly org/app | Platform can see `stamps-sh`; production app is not created. | Log into Fly org `stamps.sh`; confirm ability to view apps, Machines, releases, logs, secrets by name, IPs, certs, scale controls, billing, and rollback levers. | Same with separate account and MFA where available. | Blocked on owner proof. |
| Fly Managed Postgres | Staging MPG exists from prior work; production MPG is not created. | Confirm ability to list backups, create backup, view restore controls, view billing/capacity, and manage production attachment after provisioning. | Same with separate account and MFA where available. | Blocked on production provisioning and owner proof. |
| Stripe | Staging test-mode webhook work was previously proved; no production Stripe changes in this slice. | Confirm test and live dashboard access for Payments, Checkout Sessions, webhook endpoints/events, refunds, disputes, branding, payment methods, and account settings. | Same with separate account and MFA where available. | Blocked on owner proof. |
| Lob | Staging test-mode provider posture exists; no live Lob changes in this slice. | Confirm test and live dashboard access for Letters, Address Verification logs, webhook endpoints/events, billing, postage/account settings, API mode separation, and provider status. | Same with separate account and MFA where available. | Blocked on owner proof. |
| DNS | Public DNS currently has Porkbun mail forwarding and Porkbun-hosted `www`/`ssh` targets. | Confirm registrar/DNS access for apex, `www`, `ssh`, mail routing, TTLs, certificate validation records, and rollback. | Same with separate account and MFA where available. | Blocked on owner proof. |
| GitHub | Local repo worktree access exists for Platform; main is ahead of origin in this local integration repo. | Confirm repository admin/maintainer access, branch protections, release tags, deployment evidence, security settings, and rollback refs. | Same with separate account and MFA where available. | Blocked on owner proof. |
| Central logs | Proposed Fly Log Shipper config added; no sink token or app deployment. | Approve Better Stack Logs or an equivalent sink, retention, access roles, redaction sampling, and alert/search access. | Same with separate account and MFA where available. | Blocked on owner sink decision/token. |
| Uptime checks | Proposed monitor definitions below; no monitors created. | Create or approve monitors for HTTPS `/healthz`, public web, and SSH TCP `23234`; confirm alert delivery. | Same with separate account and MFA where available. | Blocked on owner monitor provider/access. |
| Support inbox | DNS mail forwarding exists; receipt/reply not verified. | Complete the receipt/reply proof above and confirm ticket tagging/escalation. | Same with separate account and MFA where available. | Blocked on owner email proof. |
| Incident channel | No owner-approved channel identified in repo. | Name the launch incident channel and confirm payment, fulfillment, platform, support, abuse/privacy, and policy responders. | Confirm backup owner can receive and acknowledge alerts. | Blocked on owner channel selection. |

## Central Log Export Proposal

Selected proposal: Fly Log Shipper to Better Stack Logs for the first
production lane.

Reason:

- It follows Fly's supported log export path.
- It keeps application code unchanged.
- It can be scoped to `snailmail-production` only.
- Better Stack can also host uptime checks, keeping the first observability
  surface small.

Repo config prepared:

```text
deploy/fly/production-log-shipper/fly.toml
```

Proposed footprint:

```text
Fly app: snailmail-production-log-shipper
Fly org: stamps.sh / stamps-sh
Region: iad
Image: ghcr.io/superfly/fly-log-shipper:latest
Subject filter: logs.snailmail-production.>
Queue: snailmail-production-log-shipper
Public exposure: none
Fly services: none
Initial sink: Better Stack Logs / Logtail
Initial retention: 30 days, unless owner/legal chooses a different period
```

The repo config intentionally omits `[[services]]` because this background log
shipper does not need public ingress, and `flyctl config validate --strict`
accepts the no-service config without warnings.

Prepared command path, not run in this slice:

```bash
export FLY_ORG_CLI="stamps-sh"
export LOG_SHIPPER_APP="snailmail-production-log-shipper"

flyctl apps create "$LOG_SHIPPER_APP" --org "$FLY_ORG_CLI"

flyctl tokens create readonly "$FLY_ORG_CLI"

flyctl secrets set -a "$LOG_SHIPPER_APP" \
  ACCESS_TOKEN="<readonly-fly-token>" \
  LOGTAIL_TOKEN="<better-stack-logs-source-token>"

flyctl deploy \
  --config deploy/fly/production-log-shipper/fly.toml \
  --app "$LOG_SHIPPER_APP" \
  --remote-only
```

Owner inputs required before implementation:

```text
Better Stack team/account selected
Better Stack Logs source token provided through owner-approved secret path
Retention period approved
Owner and backup-owner access confirmed
Alert/search access confirmed
Approval to create the Fly log shipper app
Approval to create a Fly readonly org token for log export
```

Verification to record after implementation:

```text
log_shipper_app:
fly_release:
image:
subject_filter:
sink_provider:
retention:
owner_access:
backup_owner_access:
sample_window:
production_log_sample_redaction_result:
```

Redaction sampling must check only metadata and representative operational log
lines. Do not copy private letter content, full addresses, raw checkout URLs,
invite codes, provider URLs, raw provider IDs, or secrets into evidence notes.

## Uptime Check Proposal

Selected proposal: Better Stack Uptime monitors in the same owner-controlled
Better Stack team as Logs. An equivalent owner-approved monitoring tool is
acceptable only if it supports HTTPS keyword/status checks, TCP port checks,
alert routing, and owner/backup-owner access.

Create these monitors only after production app, certificates, and DNS are
approved and ready.

```text
Monitor name: stamps-prod-healthz
Type: HTTPS
URL: https://stamps.sh/healthz
Method: GET
Expected status: 200
Expected body: ok
Interval: 60 seconds
Alert after: 2 consecutive failures
Recovery alert: enabled
Notify: owner-approved incident channel, owner, backup owner
```

```text
Monitor name: stamps-prod-public-web
Type: HTTPS
URL: https://stamps.sh/
Method: GET
Expected status: 200
Expected body contains: stamps.sh
Interval: 60 seconds
Alert after: 2 consecutive failures
Recovery alert: enabled
Notify: owner-approved incident channel, owner, backup owner
```

```text
Monitor name: stamps-prod-ssh-tcp
Type: TCP
Host: stamps.sh
Port: 23234
Expected result: TCP connection succeeds
Interval: 60 seconds
Alert after: 2 consecutive failures
Recovery alert: enabled
Notify: owner-approved incident channel, owner, backup owner
```

Optional after `ssh.stamps.sh` is intentionally cut over:

```text
Monitor name: stamps-prod-ssh-alias-tcp
Type: TCP
Host: ssh.stamps.sh
Port: 23234
Expected result: TCP connection succeeds
Interval: 60 seconds
Alert after: 2 consecutive failures
Recovery alert: enabled
Notify: owner-approved incident channel, owner, backup owner
```

Verification to record after implementation:

```text
monitor_name:
provider:
target:
check_type:
expected_result:
owner_access:
backup_owner_access:
alert_route:
test_failure_or_manual_test_result:
recovery_notification_result:
```

## Incident Channel Proposal

No owner-approved incident channel exists in repo evidence yet.

Minimum acceptable launch path:

```text
Channel/tool:
Primary owner:
Backup owner:
Support responder:
Payment responder:
Fulfillment responder:
Platform responder:
Policy/privacy/abuse responder:
Alert sources connected: uptime, central logs, Stripe, Lob, support inbox
```

The incident channel must be usable without pasting secrets, full addresses,
letter contents, checkout URLs, invite codes, raw provider IDs, or raw provider
URLs.

## Launch Gate Result

Result: blocked pending owner actions.

Exact missing owner inputs:

```text
1. support@stamps.sh receipt and reply proof with owner and backup-owner access.
2. Owner and backup-owner dashboard access confirmation for Fly, Stripe, Lob,
   DNS, GitHub, central logs, uptime checks, support inbox, and incident
   channel.
3. Better Stack Logs source token or owner-approved equivalent sink credentials.
4. Approval to create and deploy snailmail-production-log-shipper.
5. Better Stack Uptime account/team or owner-approved equivalent monitor tool.
6. Owner-approved incident channel and alert recipients.
```

No production provisioning, DNS cutover, provider secret change, fulfillment
enablement, worker-loop enablement, or live-send behavior change should proceed
from this slice.

## References

- Launch Operations checklist: `docs/product-architecture-direction.md`
- Production plan: `docs/production-environment-plan.md`
- Pre-cutover runbook: `docs/production-precutover-readiness-runbook-2026-06-01.md`
- Fly log export docs: https://fly.io/docs/monitoring/exporting-logs/
- Fly logs API options: https://fly.io/docs/monitoring/logs-api-options/
