# Staging Stripe Checkout Preview Link Proof Blocked - 2026-06-02

Status: blocked before checkout creation.

The requested proof target is current `main` commit
`d3d05133c18186bed206a27fb6c0ea7aa46e4036`, plus the follow-up customer-copy
fix from `Preview the exact PDF before paying` to `Letter Preview`.

Staging was checked before running the proof:

```text
App: snailmail-staging
Observed Fly release version: v36
Observed Fly release ID: rel_krm823m18180yxw4
Observed status: deployed
```

That staging release still does not expose the required `Letter Preview` Stripe
custom-text copy, and this agent does not deploy. Running the acceptance proof
now would test the wrong deployed build and would not prove the required
customer-facing Stripe Checkout copy.

## Not Run

- No fresh SSH/TUI checkout was created for this blocked proof.
- No Stripe Checkout Session was created for this blocked proof.
- No test payment was attempted.
- No parity audit was run for this blocked proof.
- No fulfillment handoff order was produced.

## Guardrails Held

- No deployment.
- No production config change.
- No `/pay` runtime behavior change.
- No payment read-model setting change.
- No fulfillment enablement.
- No live sends.
- No worker loop enablement.
- No migrations.
- No apply path.
- No raw checkout tokens, raw Stripe Checkout URLs, provider object IDs, full
  addresses, letter body, invite codes, database URLs, or PDF bytes preserved.

## Next Step

After Platform deploys the copy-fix commit, rerun
`docs/stripe-checkout-preview-link-proof-plan-2026-06-02.md` against that exact
Fly release. The proof must create a fresh 2+ page staging letter, verify
`Letter Preview: open preview` inside Stripe Checkout, confirm the preview opens
in a new tab with exact persisted PDF bytes, complete Stripe test payment, and
require limited/full parity `mismatches: 0`.
