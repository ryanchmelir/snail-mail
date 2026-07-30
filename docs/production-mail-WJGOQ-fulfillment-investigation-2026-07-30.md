# Production mail_WJGOQ fulfillment investigation

Date: 2026-07-30

## Summary

`mail_WJGOQ` was paid in production, but no Lob letter existed because the app never created a fulfillment submission. Stripe payment state converged successfully; Lob was not called.

Production support lookup showed:

- customer mail reference: `mail_WJGOQ`
- order id: `order_43a55f0c7690b032279912314098a616`
- order/payment state: paid
- recipient validation: approved, Lob live
- return address snapshot: present
- return address validation on order: missing
- fulfillment submission: missing

The immediate blocker was `return_address_validation_missing`, followed by `fulfillment_submission_missing`.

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

The slice also adds a support-safe recovery command for historical paid orders that already have a return address snapshot but are missing the validation id:

- dry-run by default
- apply requires `--apply --confirm-order-return-validation`
- no direct database edits
- no address/body/provider id output
- only attaches current sender-profile validation when it exactly matches the order return snapshot

## Recovery After Deploy

After deploying this slice, run the recovery as an operator:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders attach-return-validation --order-id order_43a55f0c7690b032279912314098a616 --dry-run"'
```

If the dry-run reports no issues and `ready: true`, attach the validation:

```bash
flyctl ssh console -a snailmail-production --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders attach-return-validation --order-id order_43a55f0c7690b032279912314098a616 --apply --confirm-order-return-validation"'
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
