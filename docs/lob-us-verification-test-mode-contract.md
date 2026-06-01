# Lob US Verification Test-Mode Contract

Date reviewed: 2026-06-01.

Source of truth: Lob's official US Verifications Test Env documentation.

## Official Test-Mode Rule

With a Lob `test_...` API key, US Verification does not perform real address
verification, automatic correction, or standardization for arbitrary addresses.
It returns meaningful fixture responses only when the request uses Lob's
specific fixture values in `primary_line` or `address`.

When using `primary_line`, Lob's docs require an arbitrary five-digit
`zip_code`; the documented example is `11111`.

## Fixture Payload Shape

For stamps.sh staging and automated proof, documented Lob fixture values must be
sent as component requests with:

- `primary_line`: exactly the documented fixture value, lower-case, for example
  `deliverable`, `missing unit`, `incorrect unit`, or
  `undeliverable block match`;
- `zip_code`: `11111`, or the first five digits from an entered fixture last
  line if present;
- `recipient`: allowed and passed through for request ownership/debugging;
- no `city`, `state`, `secondary_line`, or app-provided street components for
  fixture requests.

The app accepts either a single-line fixture entry, such as `deliverable`, or a
fixture first line with any normal-looking last line, such as the fixture value
followed by `Test, FL 11111`. In both cases the Lob request is reduced to the
fixture `primary_line` plus a five-digit `zip_code`.

Structured fixture input follows the same rule: the fixture value must be in
`street_1`, which the adapter sends as Lob `primary_line`; the app-provided
city/state fields are intentionally omitted for fixture requests.

Documented US Verification fixture values currently recognized by the adapter:

- `commercial highrise`
- `residential highrise`
- `residential house`
- `po box`
- `rural route`
- `puerto rico`
- `military`
- `department of state`
- `deliverable`
- `missing unit`
- `incorrect unit`
- `unnecessary unit`
- `undeliverable block match`
- `undeliverable no match`

## Non-Fixture Payload Shape

For ordinary structured US addresses, including arbitrary real-looking
addresses under a Lob test key, the adapter sends normal components directly
from the structured fields:

- `primary_line`
- optional `secondary_line`
- `city`
- `state`
- `zip_code`
- `recipient`

For legacy line-only records, the adapter may parse mailing lines into those
components as a compatibility fallback. For unparseable non-fixture legacy
input, the adapter falls back to Lob's single-line `address` field.

A Lob `test_...` key response for an arbitrary non-fixture address must not be
represented as real deliverability proof. The app maps that case to
`provider_unavailable` / `block_provider_unavailable` with reason
`lob_test_fixture_required`, even if Lob's test endpoint returns an
`undeliverable` sample response.

Live keys keep strict provider-evidence classification. Fixture-looking text in
live mode does not activate the test-fixture shortcut; live responses still need
normal evidence such as DPV/signals to auto-continue.

## Local Verification

Covered by tests:

- exact outgoing request body for `deliverable`;
- exact outgoing request body for `missing unit`;
- exact outgoing request body for `incorrect unit`;
- exact outgoing request body for `undeliverable block match`;
- exact outgoing request body for one arbitrary real-looking address;
- arbitrary test-key non-fixtures fail closed as provider unavailable, not real
  undeliverability proof;
- live-key fixture-looking responses do not use the test-fixture shortcut.

The operator command for staging proof is:

```sh
./snailmail-admin address validations lob-test-fixtures \
  --confirm-lob-test-mode
```

It requires `SNAILMAIL_ADDRESS_VALIDATION_PROVIDER=lob` and a Lob API key that
begins with `test_`. It prints fixture labels, statuses, decisions, and reason
codes only; it does not print full names, address lines, provider response
bodies, or secrets.

Staging proof for this contract is recorded in
`docs/lob-us-verification-test-mode-staging-proof-2026-06-01.md`.
