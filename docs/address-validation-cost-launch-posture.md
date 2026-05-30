# Address Validation Cost Launch Posture

This posture is for the first controlled launch/pilot only. It does not enable
live mail and does not introduce autocomplete.

## Unit Cost Source

Use `--lob-unit-cost-cents 5` for launch estimates unless the Lob dashboard or
signed contract shows a lower account-specific rate.

- Source: [Lob Help Center: AV pricing](https://help.lob.com/address-verification/ready-to-start-av/av-pricing)
- Source publication timestamp shown by Lob: June 23, 2025 21:03
- Accessed for this launch posture: May 30, 2026
- Product/plan row used: US verification, Developer, monthly billing
- Included requests shown by source: 300 API requests/month
- Additional request price shown by source: `$0.050`
- Operator command value: `--lob-unit-cost-cents 5`

This deliberately uses the public Developer monthly overage price as the
conservative default. Before live launch, the operator may replace it only with
an account-specific rate copied from Lob Dashboard Billing or a signed Lob
contract, and must record that replacement source and date in the launch notes.

## Operator Command

Run this during preflight and after each pilot window:

```sh
go run ./cmd/snailmail-admin address validations usage \
  --since 2026-06-01 \
  --until 2026-06-02 \
  --provider lob \
  --lob-unit-cost-cents 5
```

For a whole pilot window, use exact UTC dates or RFC3339 timestamps that match
the approved pilot window. The report is read-only and counts persisted
validation snapshots only.

## Pilot Thresholds

Treat address checks as too high and pause the pilot if any threshold is crossed:

- Warning: more than 25 Lob address verification requests in one UTC day.
- Hard stop: more than 50 Lob address verification requests in one UTC day.
- Hard stop: more than 100 Lob address verification requests across the entire
  initial pilot.
- Hard stop: more than 3 Lob address verification requests per intended pilot
  mailpiece after excluding one-time return-address setup checks.

At the public Developer monthly overage price, the 100-request hard stop is at
most `$5.00` of metered overage after included requests. The dollar amount is
not the only concern; crossing the threshold may indicate an accidental passive
validation path.

If any threshold is crossed:

- stop new pilot traffic;
- inspect recent TUI/account/checkout/fulfillment paths for unexpected provider
  calls;
- confirm no autocomplete, polling, reconnect, autosave, preview, or fulfillment
  code path is spending validation requests;
- keep live sends disabled until the principal review records the cause.

## Explicitly Out Of Scope

Autocomplete remains out of scope for launch. Lob's US Autocomplete may be
included in Address Verification plans, but it is still a separate paid-product
and UX decision for stamps.sh because it changes user behavior, rate-limit
exposure, and support expectations.

## Postgres Contract Follow-Up

`SNAILMAIL_TEST_DATABASE_URL` was checked again on May 30, 2026 in the address
worktree and was not present, so the real Postgres store contract could not run.
The skipped command was:

```sh
go test -v ./internal/storage/postgres -run TestStoreContractPostgres -count=1
```

Run and append the real result here as soon as a real
`SNAILMAIL_TEST_DATABASE_URL` is available.
