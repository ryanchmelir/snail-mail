# Fly Staging Cost Note

Date: 2026-05-30
Status: full Fly architecture accepted; staging API created; SSH/TUI proof
adds one staging Machine.

This note estimates the exact proposed Fly staging footprint before anyone runs
provisioning.

Architecture decision update: Option A, full Fly, is accepted. Managed Postgres
is approved despite the higher price floor. This note remains for cost
transparency, not for provider selection.

## Proposed Footprint

- Fly app: `snailmail-staging`
- Active processes:
  - one `api` process group running `/app/snailmail-api`
  - one `sshd` process group running `/app/snailmail-sshd`
- Operator binary: `/app/snailmail-admin`, packaged in the same image for
  one-shot `flyctl ssh console` commands
- Deferred processes: fulfillment worker
- Region: `iad`
- App Machine assumption for approval: two always-on `shared-cpu-1x` Machines
  with 256MB RAM, one for API and one for SSH/TUI
- Database: Fly Managed Postgres cluster `snailmail-staging-pg`
- Database plan: Managed Postgres `Basic`, Shared-2x CPU, 1GB memory
- Database storage: 10GB provisioned storage

## Expected Baseline Cost

Expected always-on staging baseline:

```text
API Machine, shared-cpu-1x 256MB in iad:     $1.94/month
SSH Machine, shared-cpu-1x 256MB in iad:     $1.94/month
Managed Postgres Basic plan:                $38.00/month
Managed Postgres storage, 10GB at $0.28/GB: $2.80/month
--------------------------------------------------------
Estimated baseline:                         $44.68/month
```

Budget as roughly `$45/month` before any meaningful public egress, optional
support plan, custom domain, dedicated IPv4, static egress IP, extra Machines,
larger database storage, or non-staging services.

## Paid Immediately

- Creating the Managed Postgres cluster starts prorated Managed Postgres plan
  and provisioned storage billing.
- Deploying or starting the API or SSH Machine starts prorated Machine billing.
- Any future dedicated IPv4, static egress IP, custom certificate outside free
  allowance, larger Machines, or extra process group Machines would add cost.

Creating an empty app name and staging secrets should not be the meaningful
cost center; the running Machine and Managed Postgres cluster are.

## Deferrable

Defer these until a later owner-approved slice:

- Fulfillment worker process group.
- Lob test-mode verification secrets, unless a separate Lob smoke check is in
  scope.
- Any live Lob secret or `SNAILMAIL_FULFILLMENT_LIVE_SENDS=true`.
- Dedicated IPv4, static egress IP, custom hostname, support plan, object
  storage, Redis, and extra regions.
- Always-on API after the dry-run window, if the owner wants to pause staging
  between verification windows.

## Rejected Cheaper Option

Before the architecture decision, the cheaper Fly-only alternative was a
single-node unmanaged Fly Postgres staging database. That option is not approved
for this launch path.

Historical estimate:

- Keep the same `snailmail-staging` API app and one `shared-cpu-1x` 256MB API
  Machine.
- Replace Managed Postgres with one unmanaged Fly Postgres dev/single-node
  cluster in `iad`.
- Budget roughly `$2/month` for the single-node dev database Machine plus
  `$1.50/month` for a 10GB volume, plus the API Machine at `$1.94/month`.
- Historical cheaper baseline: roughly `$5.50/month`, before snapshots,
  bandwidth, and optional extras.

Tradeoff: unmanaged Fly Postgres is explicitly unsupported by Fly.io Support and
puts backup, restore, upgrade, and disaster-recovery responsibility on us. It is
not the accepted staging or production path after the full-Fly decision.

## Pricing Sources

- Fly Resource Pricing: https://fly.io/docs/about/pricing/
- Fly Managed Postgres pricing: https://fly.io/docs/mpg/#pricing
- Fly Cost Management: https://fly.io/docs/about/cost-management/
