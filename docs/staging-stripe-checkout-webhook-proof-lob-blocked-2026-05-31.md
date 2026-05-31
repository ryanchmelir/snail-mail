# Staging Stripe Checkout/Webhook Lob Validation Proof Blocked - 2026-05-31

## Requested Operation

Run a fresh Fly staging SSH/TUI Stripe proof after Platform deploys current
main and switches staging address validation to Lob test mode.

Acceptance requires a new paid order on the fixed release with:

- first-party `/pay/<redacted-token>` link from SSH/TUI;
- Stripe hosted Checkout with stamps.sh branding;
- Stripe test payment completion;
- signed webhook convergence to paid;
- dark stamps.sh `/pay/<redacted-token>/success` return page with
  `Cache-Control: no-store`;
- post-paid `/pay/<redacted-token>` reopening without redirecting to Stripe;
- `recipient_validation_approved=true`;
- `return_validation_approved=true`;
- zero payment read parity mismatches.

The prior paid order
`order_1cce97c75b4c246b06baa592f3a46e47` must not be reused.

## Result

Blocked before creating checkout.

Staging is still running the previous v16 release/runtime configuration with
`SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake`. Creating another paid checkout
under this target would not satisfy the Lob-validation acceptance criteria and
would risk producing another unusable Fulfillment handoff candidate.

No new SSH/TUI checkout was created. No Stripe Checkout was opened. No
`mail_order_id` is handed to Fulfillment from this run.

## Target Evidence

Health:

```text
curl -fsS https://snailmail-staging.fly.dev/healthz: ok
```

Local integration baseline in this worktree:

```text
Branch: codex/web-checkout-bridge-lob-staging-proof
HEAD: 5a9f1ca Merge branch 'codex/web-checkout-bridge-staging-paid-order-proof'
Contains SSH checkout validation wiring fix: yes
```

Fly release observed:

```text
App: snailmail-staging
Org slug: stamps-sh
Release version: 16
Fly release ID: rel_8ld7y41p1dp0ynwo
Image: registry.fly.io/snailmail-staging:deployment-01KSZ03EZZZD55QCBW3FEDM4TW
api: version 16, iad, started, 1/1 checks passing
sshd: version 16, iad, started, 1/1 checks passing
```

Runtime environment check from inside the Fly API process:

```text
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=fake
SNAILMAIL_FULFILLMENT_PROVIDER=fake
SNAILMAIL_PAYMENT_READ_MODEL=order_attempt
LOB_API_KEY_MODE=test
```

The Lob API key is present in test mode, but staging address validation is not
using Lob. The fulfillment provider being `fake` is not by itself a blocker for
Web Checkout's paid-order proof, but it confirms this is not the Lob-validation
target requested by the assignment.

## Stop-The-Line Criteria Hit

```text
address_validation_provider_not_lob
deployed_target_not_fixed_lob_validation_runtime
```

Because `recipient_validation_approved=true` must come from the fresh paid
order, the proof must stop before creating payment state under the wrong
runtime.

## Required Unblock

Platform should deploy/restart staging so both API and SSHD process groups run
the current main release and the runtime check reports:

```text
SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob
LOB_API_KEY_MODE=test
```

After that, Web Checkout should rerun the full SSH/TUI Stripe proof and only
hand Fulfillment a `mail_order_id` if the fresh paid order reports:

```text
recipient_validation_approved: true
return_validation_approved: true
```

## Guardrails Preserved

```text
Fresh checkout created: no
Prior paid order reused: no
Stripe Checkout opened: no
Payment read-model flip: no
/pay runtime behavior changed: no
Web Checkout --apply run: no
Fulfillment enabled: no
Fulfillment worker loop: no
Fulfillment live sends: no
Live Lob sends: no
Secrets committed or printed in this report: no
Checkout tokens committed or printed in this report: no
Raw Stripe URLs committed or printed in this report: no
Addresses or letter contents committed or printed in this report: no
```
