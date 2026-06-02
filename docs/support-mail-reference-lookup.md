# Support Mail Reference Lookup

Status: implemented as a read-only admin/operator lookup. It starts from the
customer-visible `mail_...` reference shown in the terminal UI and returns a
redacted support view without requiring manual database access.

## Command

```sh
snailmail-admin payments orders support-lookup \
  --mail-ref mail_XXXXX \
  [--receipt-email customer@example.com] \
  [--around 2026-06-02T18:30:00Z] \
  [--window 24h]
```

The lookup scans legacy payment intents as the current support index, computes
the same customer reference seed order as the TUI, then joins to the
dual-written `MailOrder`, latest `PaymentAttempt`, checkout link, rendered
artifact metadata, address-validation summaries, and fulfillment submission
state.

`--receipt-email` and `--around` are disambiguators. If more than one order
matches the short reference after filters are applied, the command prints
redacted candidates and sets `support_next_action_collect_more_info: true`
instead of choosing one.

## Output Contract

The support view includes:

- payment state, legacy payment-intent status, latest attempt status, checkout
  session state, and paid timestamp when available;
- page count, currency, amount, rendered-artifact IDs, byte counts, and whether
  an artifact hash is present;
- recipient and return address-validation status, approval flag, provider, and
  redacted support-summary labels such as `checked`, `standardized_for_mailing`,
  `needs_user_choice`, `undeliverable`, `provider_unavailable`, `stale_mismatch`,
  and `missing`;
- fulfillment submission state, provider presence, attempt count, and lifecycle
  timestamps;
- support next-action flags for collect-more-info, payment completion, retry,
  fulfillment wait, fulfillment investigation, and data mismatch investigation.

The command must not print letter body, preview text, full names, full
addresses, checkout URLs, invite codes, raw Stripe IDs, raw Lob IDs, provider
URLs, card/bank data, database URLs, or secrets. Receipt email is only printed
in redacted form.

## Scope

This is a support/admin read model only. It does not mutate records, expire
checkout links, create retry attempts, flip payment reads, change `/pay`
behavior, enable fulfillment, or submit mail.
