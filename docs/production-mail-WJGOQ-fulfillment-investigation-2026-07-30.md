# Production mail_WJGOQ fulfillment investigation

Date: 2026-07-30

## Summary

`mail_WJGOQ` was paid in production, but no Lob letter existed because the app never created a fulfillment submission. Stripe payment state converged successfully; Lob was not called.

Production support lookup showed:

- customer mail reference: `mail_WJGOQ`
- order id: `order_43a55f0c7690b032279912314098a616`
- order/payment state: paid
- recipient validation: approved, Lob live
- return address snapshot: missing
- return address validation on order: missing
- fulfillment submission: missing

The immediate blocker was `order_return_address_missing`, followed by
`return_address_validation_missing` and `fulfillment_submission_missing`.

## Root Cause

Checkout did not persist an approved return-address validation id onto `mail_orders`. Fulfillment queueing and submission readiness then depended on return-address validation being discoverable later from mutable sender-profile state. That allowed a paid production order to exist without the order-level return validation evidence required by fulfillment.

The failure was not caused by Stripe payment state, Lob dashboard visibility, or a Lob API rejection. No Lob request was attempted for this order.

## Fix

This slice adds an order-level return validation contract:

- `mail_orders.return_address_validation_id`
- checkout requires an approved sender/return profile before provider checkout
- checkout snapshots return name, return address, and return validation id onto the mail order
- fulfillment queueing and worker submission use the paid order snapshot, not mutable sender-profile state
- admin detail/support lookup report order-level return validation state
- payment retry follows the same return-validation gate

The slice also adds support-safe recovery commands for historical paid orders:

- `attach-return-validation` covers orders that already have a return-address
  snapshot but are missing the validation id.
- `attach-return-profile-snapshot` covers orders like `mail_WJGOQ`, where the
  historical order is missing the whole return snapshot. It checks the current
  approved sender profile for the same order user, refuses existing fulfillment
  submissions, and applies only with
  `--apply --confirm-current-sender-profile-snapshot`.
- Both commands dry-run by default.
- Neither command direct-edits database rows outside the app/store boundary.
- Neither command prints full addresses, letter bodies, checkout URLs, raw
  provider ids, or secrets.

Important correction from the first production repair attempt: if
`attach-return-validation` reports `order_return_address_missing`, it exits
before checking the current sender profile. In that state,
`sender_profile_present: false` is not evidence that the user's sender profile
is absent; it only means that command was not the right recovery path for this
legacy order shape.

The corrected `attach-return-profile-snapshot` dry-run was tested read-only
against production with a temporary admin binary built from this branch. It
confirmed the real `mail_WJGOQ` shape:

- order return snapshot missing
- sender profile present
- sender profile validation id not attached
- app validation history resolves the return address as approved/ready
- no fulfillment submission exists
- snapshot repair is ready
- issue count is zero

## Platform / Release Handoff

Branch:

```text
codex/production-fulfillment-return-validation
```

Worktree:

```text
/Users/ryanchmelir/Documents/GitHub/snail-mail-production-fulfillment-return-validation
```

Fix commit:

```text
091e9bc71b3eb79a2c2afaa5723d566e0a13e44d
```

Assignment:

- Ship the production incident fix to `snailmail-production`.
- Deploy an integrated source commit that contains fix commit `091e9bc` or later.
- Run migration `0024_mail_order_return_validation.sql` through the normal app migration path.
- Repair and queue exactly this paid production order after deploy:
  `order_43a55f0c7690b032279912314098a616`.

Release guardrails:

- Use a clean Platform release worktree and a `codex/platform-*` branch.
- Do not patch application behavior in the release worktree unless a deploy-only
  blocker is found and recorded.
- Do not direct-edit production database rows.
- Do not broad-scan, broad-queue, or broad-submit paid orders.
- Do not print secrets, full addresses, letter body text, checkout URLs, raw
  provider ids, or webhook payloads in docs.
- Preserve current production runtime posture unless the owner separately
  approves a change.

Required deploy evidence:

- Source commit deployed.
- Fly release id, version, and image.
- API, SSHD, and worker Machines healthy.
- `https://stamps.sh/healthz` returns `ok`.
- Public pages return `200`.
- SSH TCP reaches the auth boundary.
- Runtime posture: invite gate, Stripe mode, Lob mode, fulfillment provider,
  fulfillment enabled, worker loop, and live-send flag.
- Admin binary exposes `payments orders attach-return-validation`,
  `payments orders attach-return-profile-snapshot`, and
  `fulfillment queue paid-order --confirm-live-send --confirm-queue-one`.

Required recovery evidence:

- Dry-run return-profile snapshot attach for
  `order_43a55f0c7690b032279912314098a616` reports no issues,
  `sender_profile_present: true`, `return_validation_ready: true`, and
  `snapshot_ready: true`. `sender_profile_return_validation_present` may be
  false for this legacy order; that is acceptable when
  `return_validation_ready` is true because the app validation history resolved
  the approved return-address validation.
- Apply return-profile snapshot attach succeeds for only that order.
- Dry-run fulfillment queue reports no issues and exactly one ready order.
- Apply fulfillment queue creates exactly one fulfillment submission for only
  that order.
- Post-queue order detail/support lookup for `mail_WJGOQ` no longer reports
  `return_address_validation_missing` or `fulfillment_submission_missing`.
- Worker/provider inspection shows the fulfillment submission progressing to
  the normal Lob live state, or records the exact support-safe blocker if Lob
  rejects the request.
- Release worktree passes `git diff --check`; run broader tests only if the
  release engineer changes code or resolves merge conflicts.

Stop immediately if:

- Any dry-run reports a nonzero issue count.
- The current sender-profile validation is missing, stale, unapproved, or not
  ready.
- More than one order or more than one fulfillment submission is selected.
- The admin command output exposes full address lines, body text, checkout URLs,
  raw provider ids, or secrets.
- Worker logs show nonempty submit/claim errors after queueing.

## Recovery After Deploy

After deploying this slice, run the recovery as an operator:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders attach-return-profile-snapshot --order-id order_43a55f0c7690b032279912314098a616 --dry-run"'
```

If the dry-run reports no issues, `sender_profile_present: true`,
`return_validation_ready: true`, and `snapshot_ready: true`, attach the current
approved sender profile snapshot to this historical order:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders attach-return-profile-snapshot --order-id order_43a55f0c7690b032279912314098a616 --apply --confirm-current-sender-profile-snapshot"'
```

Then queue the already-paid order:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin fulfillment queue paid-order --order-id order_43a55f0c7690b032279912314098a616 --dry-run"'
```

If the dry-run reports no issues and exactly one ready order, queue it for the live production worker:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin fulfillment queue paid-order --order-id order_43a55f0c7690b032279912314098a616 --confirm-live-send --confirm-queue-one"'
```

Finally confirm state:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders detail --order-id order_43a55f0c7690b032279912314098a616"'
```

If a fulfillment submission exists, inspect provider state by submission id:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin fulfillment submissions inspect-provider --submission-id <fulfillment_submission_id>"'
```

## Verification

- `git diff --check`
- `go test ./internal/storage/... -count=1`
- `go test ./internal/app -count=1`
- `go test ./cmd/snailmail-admin -count=1`
- `go test ./internal/tui -count=1`
- `go test ./...`
- `go vet ./...`
