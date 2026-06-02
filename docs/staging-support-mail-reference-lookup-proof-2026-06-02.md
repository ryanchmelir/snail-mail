# Staging Support Mail Reference Lookup Proof - 2026-06-02

Status: passed for observable staging behavior. The ambiguous-reference branch
was not observable with the current staging data through read-only operator
surfaces; it remains covered by the committed admin command test named
`TestAdminPaymentsOrdersSupportLookupAmbiguousReturnsCandidates`.

## Scope

Run the staging acceptance proof for:

```sh
snailmail-admin payments orders support-lookup
```

Guardrails held:

- no `/pay` behavior changes;
- no payment read-model setting changes;
- no checkout creation;
- no fulfillment enablement or mail submission;
- no migrations;
- no `--apply` path;
- no provider URLs, checkout URLs, invite codes, raw Stripe IDs, raw Lob IDs,
  full addresses, or letter content preserved in this report.

## Target

- App: `snailmail-staging`
- Fly release: `v29`
- App status: deployed
- Hostname: `snailmail-staging.fly.dev`
- Command path: Fly SSH console into `/app`, then packaged
  `./snailmail-admin`

The deployed admin binary includes:

```text
snailmail-admin payments orders support-lookup --mail-ref mail_XXXXX [--receipt-email EMAIL] [--around RFC3339] [--window 24h]
```

## Existing Reference

No customer-visible staging `mail_...` reference was already preserved in the
repo docs. I used the previously approved staging `mail_order_id` only as a
read-only locator, then derived the TUI reference from the rendered artifact
hash using the same FNV/base36 algorithm as the TUI and support command.

- Locator order: `order_de63af5c7f76bd89b0ff7821bccf143e`
- Derived customer-visible reference: `mail_1C40B`
- Artifact hash: intentionally omitted from this report

Locator command:

```sh
flyctl ssh console --app snailmail-staging --org stamps-sh \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders detail --order-id order_de63af5c7f76bd89b0ff7821bccf143e"'
```

The locator output was redacted by the existing command: it printed app/domain
IDs and metadata, provider-reference presence booleans, validation summaries,
and fulfillment status, but did not print full addresses, letter content,
checkout URLs, raw Stripe IDs, or raw Lob IDs.

## Found Lookup

Command:

```sh
flyctl ssh console --app snailmail-staging --org stamps-sh \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders support-lookup --mail-ref mail_1C40B"'
```

Result summary:

```text
payment_order_support_lookup=true
lookup: mail_reference
mail_reference: mail_1C40B
result: found
payment_intents_scanned: 13
candidate_count: 1
receipt_email_filter_present: false
around_filter_present: false
mail_order_id: order_de63af5c7f76bd89b0ff7821bccf143e
letter_state: submitted_to_provider
mail_order_status: paid
mail_order_paid_at: 2026-05-31T13:46:46Z
receipt_email_present: false
payment_state: paid
payment_intent_status: succeeded
paid_at: 2026-05-31T13:46:46Z
latest_attempt_number: 1
attempt_count: 1
latest_attempt_status: paid
latest_attempt_provider: stripe
checkout_session_state: paid
checkout_link_status: completed
checkout_url_present: true
provider_checkout_session_present: true
provider_payment_intent_present: true
price: $2.99
currency: USD
amount_cents: 299
page_count: 1
rendered_artifact_format: application/pdf
rendered_artifact_byte_count: 830
rendered_artifact_hash_present: true
artifact_matches_order: true
recipient_validation_status: deliverable
recipient_validation_approved: true
recipient_validation_provider: lob
recipient_address_summary_state: stale_mismatch
recipient_address_summary_reason: stale
return_validation_status: deliverable
return_validation_approved: true
return_validation_provider: fake
return_address_summary_state: standardized_for_mailing
return_address_summary_decision: auto_continue
fulfillment_submission_status: submitted
fulfillment_submission_provider: lob
fulfillment_provider_submission_id_present: true
fulfillment_attempt_count: 0
fulfillment_submitted_at: 2026-06-01T13:35:15Z
support_next_action_collect_more_info: false
support_next_action_ask_customer_to_complete_payment: false
support_next_action_retry_payment: false
support_next_action_fulfillment_wait: true
support_next_action_investigate_fulfillment: false
support_next_action_investigate_data_mismatch: true
support_issue_count: 1
support_issue: recipient_address_validation_stale_mismatch
```

Acceptance notes:

- Payment state, latest-attempt state, checkout/session state, paid timestamp,
  page count, price, fulfillment state, address support summaries, and support
  next-action flags were present.
- Fulfillment state correctly showed a submitted Lob test-mode submission using
  provider presence booleans, not raw provider IDs.
- Address support summaries were present and exposed a stale recipient
  validation mismatch as a support issue without printing address lines.

## Approximate Time Filter

Command:

```sh
flyctl ssh console --app snailmail-staging --org stamps-sh \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders support-lookup --mail-ref mail_1C40B --around 2026-05-31T13:46:00Z --window 1h"'
```

Result summary:

```text
result: found
candidate_count: 1
around_filter_present: true
around: 2026-05-31T13:46:00Z
window: 1h0m0s
payment_state: paid
latest_attempt_status: paid
checkout_session_state: paid
fulfillment_submission_status: submitted
support_next_action_fulfillment_wait: true
support_next_action_investigate_data_mismatch: true
```

## Receipt Email Filter

The existing staging references checked in this proof had
`receipt_email_present: false`, so a positive receipt-email match was not
available without creating a new checkout, which this slice explicitly avoided.
I verified that the optional receipt email filter is active and redacted by
using a nonmatching receipt email.

Command:

```sh
flyctl ssh console --app snailmail-staging --org stamps-sh \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders support-lookup --mail-ref mail_1C40B --receipt-email nonmatching@example.invalid"'
```

Result summary:

```text
payment_order_support_lookup=true
lookup: mail_reference
mail_reference: mail_1C40B
result: no_result
payment_intents_scanned: 13
candidate_count: 0
receipt_email_filter_present: true
around_filter_present: false
support_next_action_collect_more_info: true
operator_note: no matching order found; verify the mail reference, receipt email, and approximate time
```

## No-Result Behavior

Command:

```sh
flyctl ssh console --app snailmail-staging --org stamps-sh \
  --command 'sh -lc "cd /app && SNAILMAIL_RUN_MIGRATIONS=false SNAILMAIL_FULFILLMENT_ENABLED=false SNAILMAIL_FULFILLMENT_LIVE_SENDS=false ./snailmail-admin payments orders support-lookup --mail-ref mail_NOPE0"'
```

Result summary:

```text
payment_order_support_lookup=true
lookup: mail_reference
mail_reference: mail_NOPE0
result: no_result
payment_intents_scanned: 13
candidate_count: 0
receipt_email_filter_present: false
around_filter_present: false
support_next_action_collect_more_info: true
operator_note: no matching order found; verify the mail reference, receipt email, and approximate time
```

## Ambiguous Behavior

No existing ambiguous `mail_...` reference was available through the deployed
operator command surface, and this proof intentionally did not create checkout
records or mutate staging data. The ambiguous branch remains covered by the
committed admin test:

```text
TestAdminPaymentsOrdersSupportLookupAmbiguousReturnsCandidates
```

That test creates two orders with the same customer-visible reference and
asserts:

- `result: ambiguous`;
- `candidate_count: 2`;
- `support_next_action_collect_more_info: true`;
- redacted candidate summaries are printed;
- sensitive names, full addresses, letter body/preview text, checkout URLs, and
  raw provider IDs are not printed.

## Redaction Check

Across the staging runs, the preserved command output did not include:

- letter body or preview text;
- full names or full addresses;
- checkout URLs or provider URLs;
- invite codes;
- raw Stripe IDs;
- raw Lob IDs;
- card or bank data;
- database URLs or secrets.

The output did include app/domain IDs, booleans indicating provider-reference
presence, lifecycle timestamps, prices, page counts, validation summaries, and
support next-action flags, which are part of the support-safe read model.
