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

## Immediate Assignments

### Web Checkout Bridge Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-web-checkout
```

Branch:

```text
codex/web-checkout-bridge-next
```

Assignment:

- Decide whether token-specific Stripe success/cancel return URLs belong in the
  next checkout coordinator slice.
- If yes, design a `CheckoutCoordinator` that can create the `CheckoutLink`
  before creating the Stripe Checkout Session.
- Keep raw Stripe URLs as fallback only.
- Keep route rate limiting documented as local/low-volume only unless shared
  rate limiting is implemented.

Expected output:

- Architecture note or code slice, depending on scope.
- Tests for any route/session behavior changed.
- Updated docs/changelog.

### Fulfillment Platform Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-fulfillment
```

Branch:

```text
codex/fulfillment-platform-next
```

Assignment:

- Build the operational retry/lease/backoff slice for the fulfillment worker.
- Ensure `submission_unknown` cannot be double-submitted and has an explicit
  recovery path.
- Keep live Lob sending blocked unless all guards are explicit.
- Decide whether `submission_unknown` should be worker-retryable, manual-review
  only, or provider-reconciliation-first.

Expected output:

- Worker lease/retry plan or implementation.
- Tests proving duplicate workers cannot submit the same letter twice.
- Updated docs/changelog.

### TUI/UX Engineer

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-tui-ux
```

Branch:

```text
codex/tui-ux-next
```

Assignment:

- Polish checkout display around `short_checkout_url`.
- Add progressive terminal niceties if safe: OSC 52 copy behind `y`, OSC 8
  hyperlink support where practical.
- Add fulfillment status surfaces using app read models only.
- Do not call storage, Stripe, Lob, or provider adapters directly from TUI.

Expected output:

- TUI changes with interaction tests.
- Clear fallback behavior for terminals that block clipboard/hyperlinks.
- Updated docs/changelog.

## Principal Integration Responsibilities

The principal/integrator should:

- Keep the integration branch clean.
- Review and merge one workstream at a time.
- Resolve shared interface conflicts deliberately.
- Maintain project context docs.
- Keep engineers unblocked with the next slice before their current one ends.
