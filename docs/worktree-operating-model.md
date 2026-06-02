# Git Worktree Operating Model

This document defines how parallel engineering agents should work on
`snail-mail`.

## Why Worktrees

Multiple agents editing one working directory caused mixed checkout,
fulfillment, TUI, docs, migration, and runtime changes to stack on the same
branch. That made ownership blurry and turned the principal/integration role
into the accidental blocker.

Use Git worktrees so each workstream has:

- Its own branch.
- Its own physical directory.
- Its own dirty working tree.
- Its own test runs and local experiments.

The integration branch becomes the reviewed baseline. Engineers branch from it,
then submit focused work back for review.

## Current Baseline

The current integration baseline is:

```text
main
```

New work should branch from that baseline unless the principal/integrator
announces a newer one.

## Directory Layout

Recommended local worktree layout:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail
/Users/ryanchmelir/Documents/GitHub/snail-mail-web-checkout
/Users/ryanchmelir/Documents/GitHub/snail-mail-fulfillment
/Users/ryanchmelir/Documents/GitHub/snail-mail-tui-ux
/Users/ryanchmelir/Documents/GitHub/snail-mail-address
```

The original `snail-mail` directory remains the principal/integration worktree.
Downstream engineers should not develop directly in that directory.

## Creating Worktrees

From the principal worktree:

```bash
cd /Users/ryanchmelir/Documents/GitHub/snail-mail

git worktree add ../snail-mail-web-checkout -b codex/web-checkout-bridge-next codex/integration-checkout-fulfillment
git worktree add ../snail-mail-fulfillment -b codex/fulfillment-platform-next codex/integration-checkout-fulfillment
git worktree add ../snail-mail-tui-ux -b codex/tui-ux-next codex/integration-checkout-fulfillment
git worktree add ../snail-mail-address -b codex/address-deliverability-next main
```

If a branch already exists, omit `-b branch-name` and pass the existing branch:

```bash
git worktree add ../snail-mail-web-checkout codex/web-checkout-bridge-next
```

Check active worktrees:

```bash
git worktree list
```

## Branch Ownership

Use these branch prefixes:

- Web Checkout Bridge Engineer: `codex/web-checkout-bridge-*`
- Fulfillment Platform Engineer: `codex/fulfillment-platform-*`
- TUI/UX Engineer: `codex/tui-ux-*`
- Address & Deliverability Engineer: `codex/address-deliverability-*`
- Principal integration/review: `codex/integration-*`

Do not share a branch between agents.

## Rules Of Engagement

- One workstream per branch.
- One vertical slice per PR/review.
- Keep commits small enough to review.
- Do not switch branches inside another engineer's dirty worktree.
- Do not make feature changes directly in the principal/integration worktree.
- Do not use `git reset --hard` or checkout away another engineer's work.
- If you need a shared interface changed, say so in your handoff and keep the
  change minimal.
- Update docs and changelog in the same branch as the behavior change.
- Run focused tests for your workstream and `go test ./...` before handoff.

## Shared Files Require Care

These files are coordination points:

- `internal/storage/store.go`
- `internal/storage/memory/store.go`
- `internal/storage/postgres/store.go`
- `internal/storage/storetest/storetest.go`
- `internal/runtime/env.go`
- `internal/api/server.go`
- `internal/api/server_test.go`
- `README.md`
- `CHANGELOG.md`
- `docs/project-context.md`

When two workstreams need the same file, land the lower-level boundary first.
For example, storage/domain changes should land before TUI presentation changes
that depend on them.

## Handoff Format

Each engineer should end a slice with:

```text
Branch:
Worktree:
Commit:
Summary:
Key files:
Verification:
Known follow-ups:
Files intentionally not touched:
```

Mention any migration, env var, webhook, or provider behavior explicitly.
If the slice changes storage, migrations, runtime config, provider adapters, or
user-facing TUI behavior, include that in the summary rather than burying it in
the file list.

## Demo Integration Checkpoints

Worktrees are for parallel development, not for keeping finished progress out
of sight. When Product needs a demo, or when two or more workstreams reach
stable handoff commits, the principal/integrator should run a demo integration
checkpoint before assigning more forward work.

Checkpoint flow:

- Confirm each workstream has committed a stable branch point.
- Merge workstreams into the integration branch one at a time, from lower-level
  boundaries toward UI consumption.
- Resolve migration numbering, shared docs, and shared interface conflicts in
  the integration worktree.
- Run `git diff --check`, `go test ./...`, `go vet ./...`, and the Postgres
  storage contract when migrations changed.
- If green, fast-forward `main` to the integration branch for Product/demo.
- Treat `main` as the demoable baseline and have new workstream branches start
  from that point, or from a new integration branch created from it.

Do not start the next development wave until Product/demo has either accepted
the integrated baseline or explicitly deferred the demo.

## Current Launch Sprint Plan

The remaining launch work should be split into small slices that minimize
cross-functional blocking. Work from lower-level proof toward integrated
release-candidate proof. Do not send "stand by" handoffs to blocked teams; send
work only when they have concrete reading, planning, implementation, or QA to
perform.

### Sprint 1: Independent Hardening Slices

### Web Checkout Bridge Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-web-checkout
```

Branch:

```text
codex/web-checkout-bridge-*
```

Assignment:

- Prepare the production checkout readiness slice.
- Prove hosted Stripe Checkout is launch-simple: first-party `/pay` routes,
  card-focused hosted Checkout, stamps.sh branding, no internal
  USPS/rendering copy, and no sensitive data on unauthenticated pages.
- Verify `/pay/{token}`, success, cancel, expired, paid, superseded, and retry
  pages use one order-attempt read model.
- Document Stripe production launch mode, webhook setup, rollback, and refund
  checks.
- Confirm payment retry/reopen flows cannot create duplicate fulfillment
  submissions for one order.

Expected output:

- Code or QA slice with focused tests for any route/session behavior changed.
- Fresh staging proof after the next release-candidate deploy if code changes
  require it.
- Updated docs/changelog.

### Fulfillment Platform Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-fulfillment
```

Branch:

```text
codex/fulfillment-platform-*
```

Assignment:

- Build the live-send safety hardening slice.
- Prove duplicate workers cannot submit the same fulfillment submission twice.
- Prove one paid order cannot create multiple active Lob submissions.
- Keep `submission_unknown` provider-reconciliation-first; do not blindly
  retry unknown provider state.
- Prepare exact-release live-send preflight commands for the next release
  candidate.
- Keep worker loop and live sends disabled.

Expected output:

- Worker lease/retry/idempotency implementation or proof, depending on what is
  already green.
- Tests proving duplicate workers cannot submit the same letter twice.
- Updated docs/changelog.

### TUI/UX Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-tui-ux
```

Branch:

```text
codex/tui-ux-*
```

Assignment:

- Run the launch-path recovery and structured-address QA slice.
- Verify structured Sender/Recipient fields fit default macOS terminal sizing.
- Verify first-letter sender profile save persists the visible receipt email.
- Verify `tab` progression through Sender and Recipient using Lob test
  fixtures, with blocked/unavailable states remaining editable.
- Verify reconnect/draft recovery, abandoned payment resume, paid state, and
  Account order detail are understandable.
- Add only app-read-model-backed TUI fixes discovered by that QA.

Expected output:

- TUI changes with interaction tests.
- Manual QA record for staging/default terminal sizing.
- Updated docs/changelog.

### Address And Deliverability Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-address
```

Branch:

```text
codex/address-deliverability-*
```

Assignment:

- Prepare the structured Lob validation production-readiness proof.
- Prove recipient and return-address validation both use structured app inputs
  and Lob provider evidence, not free-text parsing or fake-provider leftovers.
- Confirm saved-recipient and sender-profile reuse do not create duplicate Lob
  calls.
- Record usage deltas and provider modes without printing address text.
- Run the real Postgres store contract if Platform provides an approved test
  target.

Expected output:

- Staging evidence or implementation if a gap is found.
- Updated docs/changelog.
- Clear stop-the-line notes for any provider/test-mode limitation.

### Platform Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-platform*
```

Branch:

```text
codex/platform-*
```

Assignment:

- Prepare production readiness without public cutover.
- Prepare the production Fly provisioning run record from
  `docs/production-environment-plan.md`.
- Choose or propose central log retention and uptime monitoring.
- Prepare a production backup/restore drill using a non-production restore
  target.
- Prepare production SSH host-key persistence/recording and production Stripe
  webhook setup.
- Do not provision production, change DNS, set production secrets, or deploy
  until owner approval.

Expected output:

- Existing-doc updates or run records only.
- Exact owner approval points separated from engineer instructions.
- No production resource creation unless explicitly assigned.

### Public Web Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-public-web*
```

Branch:

```text
codex/public-web-*
```

Assignment:

- Finalize launch copy, not a redesign.
- Confirm pricing, support, privacy, terms, FAQ, and getting-started language.
- Remove implementation-detail positioning; the site should answer what it is,
  what it costs, how to try it, what happens after payment, and how to get
  help.
- Preserve route safety and avoid checkout/webhook collisions.

Expected output:

- Copy/content slice with route tests and browser overflow checks.
- Final list of owner decisions needed for pricing/legal/support.

### Sprint 2: Integrated Release Candidate

After Sprint 1 slices are reviewed and merged:

- Principal/integrator merges one workstream at a time into `main`, resolving
  migrations/shared docs deliberately.
- Platform deploys the exact release candidate to staging.
- Web Checkout runs a fresh SSH/TUI Stripe proof.
- Address records structured Lob recipient/return validation evidence.
- Fulfillment runs the exact-release Lob test-mode queue/submit/inspect proof
  and live-send preflight without enabling live sends.
- TUI/UX runs default-terminal, reconnect, payment-resume, and paid-state QA.

Acceptance for Sprint 2:

- `git diff --check`, `go test ./...`, and `go vet ./...` pass on the release
  candidate.
- Staging evidence is recorded against the exact release commit.
- No secrets, full addresses, letter bodies, checkout tokens, raw provider ids,
  or invite codes are recorded in shared docs.

### Sprint 3: Private Production Proof

After release-candidate staging proof:

- Platform provisions production only after owner approval.
- Platform configures DNS/certs, production backups, log export, uptime checks,
  and provider webhooks for the selected launch mode.
- Web Checkout runs a private production checkout proof.
- Address runs production-mode read-only/provider posture checks appropriate
  for the selected key mode.
- Fulfillment runs production live-send preflight with live sends still off.
- Product/principal decide whether to approve one live pilot letter.

### Additional Help

Do not add another feature engineer yet. The missing ownership is Launch
Operations / Trust and Policy:

- support mailbox and response workflow;
- refund/cancel policy;
- abuse/high-risk-mail policy;
- privacy, terms, retention, and deletion posture;
- incident/runbook ownership and owner dashboard access.

This can be an agent-assisted role plus owner/legal review, but it should not
be hidden inside Platform or Fulfillment implementation work.

## Principal Integration Responsibilities

The principal/integrator should:

- Keep the integration branch clean.
- Review and merge one workstream at a time.
- Resolve shared interface conflicts deliberately.
- Maintain project context docs.
- Keep engineers unblocked with the next slice before their current one ends.
