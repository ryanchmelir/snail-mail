# Address Validation Support Summary Staging Proof - 2026-06-02

Status: passed for deployed support-summary output on existing staging orders,
with limited state coverage from available staging data.

## Target

- Fly app: `snailmail-staging`
- Fly release version observed: `v29`
- Image observed:
  `snailmail-staging:deployment-01KT4CSEWJ4NEKSGF79A31J860`
- API and SSHD machines: started, health checks passing
- Public health check: `https://snailmail-staging.fly.dev/healthz` returned
  `ok`
- Evidence timestamp: `2026-06-02T16:29:36Z`

## Commands

Read-only order detail proof, filtered to validation status and redacted
address-summary lines only:

```sh
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders detail --order-id <known-staging-order-id> | awk '\''/^(recipient|return)_address_summary_|^(recipient|return)_validation_|^return_address_present:|^ready_|^preflight_issue_count:|^preflight_issue:/ {print}'\''"'
```

No full address/name/body leak check:

```sh
flyctl ssh console -a snailmail-staging --process-group api --command \
  'sh -lc "cd /app && for oid in <known-staging-order-ids>; do SNAILMAIL_RUN_MIGRATIONS=false ./snailmail-admin payments orders detail --order-id $oid | awk '\''/^(recipient|return)_address_summary_|^(recipient|return)_validation_|^return_address_present:|^ready_|^preflight_issue_count:|^preflight_issue:/ {print}'\''; done | grep -Ei '\''(Sensitive|Secret body|Private Lane|Return Road|Arlington|Jacksonville|Kings|^[0-9]+ .*(St|Street|Rd|Road|Lane|Way))'\'' >/tmp/address_summary_leak_check && echo address_text_leak_detected || echo no_address_text_detected"'
```

Result:

```text
no_address_text_detected
```

## Observed Safe Summary States

Known staging paid order used in previous Lob fulfillment proof:

```text
recipient_validation_status: deliverable
recipient_validation_approved: true
recipient_validation_provider: lob
recipient_address_summary_state: stale_mismatch
recipient_address_summary_evidence_category: stale_mismatch
recipient_address_summary_provider: lob
recipient_address_summary_reason: stale
recipient_address_summary_validation_present: true
recipient_address_summary_approval_present: false

return_address_summary_state: standardized_for_mailing
return_address_summary_evidence_category: safe_standardization
return_address_summary_provider: fake
return_address_summary_decision: auto_continue
return_address_summary_correction_class: safe_standardization
return_address_summary_approval_kind: user_selected_provider
return_address_summary_selected_source: provider_normalized
return_address_summary_reason: ok
return_address_summary_validation_present: true
return_address_summary_approval_present: true
```

Older staging paid order from the earlier checkout proof:

```text
recipient_validation_status: -
recipient_validation_approved: false
recipient_validation_provider: -
recipient_address_summary_state: missing
recipient_address_summary_evidence_category: missing
recipient_address_summary_reason: missing
recipient_address_summary_validation_present: false
recipient_address_summary_approval_present: false

return_address_summary_state: standardized_for_mailing
return_address_summary_evidence_category: safe_standardization
return_address_summary_provider: fake
return_address_summary_decision: auto_continue
return_address_summary_correction_class: safe_standardization
return_address_summary_approval_kind: user_selected_provider
return_address_summary_selected_source: provider_normalized
return_address_summary_reason: ok
return_address_summary_validation_present: true
return_address_summary_approval_present: true
```

## Coverage Notes

- Staging proved the deployed summary output is redacted and exposes safe state
  labels for recipient and return-address summaries.
- Available known staging orders exercised `stale_mismatch`, `missing`, and
  `standardized_for_mailing`.
- Available known staging orders did not exercise `checked`,
  `needs_user_choice`, `undeliverable`, or `provider_unavailable` through the
  support-summary command. Those states remain covered by app-level automated
  tests in this slice.
- The deployed `payments orders support-lookup` path requires a customer-facing
  mail reference and optional receipt email; no approved staging mail reference
  was available for this proof, so the proof used `payments orders detail`.
- No new deliverability logic was added during this proof.

## Postgres Store Contract

The real Postgres store contract was not run in this pass. No approved
`SNAILMAIL_TEST_DATABASE_URL` was available in the local environment, and the
live staging database was not used as a destructive store-contract target.
