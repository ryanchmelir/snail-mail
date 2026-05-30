# Address Validation Usage Observability

Address Validation requests are counted from durable validation snapshots. Each
snapshot is created by an explicit validation action, so the usage report does
not call Lob, does not revalidate addresses, and does not read or print address
lines.

## Operator Command

```sh
go run ./cmd/snailmail-admin address validations usage \
  --since 2026-05-01 \
  --until 2026-06-01 \
  --provider lob \
  --lob-unit-cost-cents 5
```

Date-only `--since` and `--until` values are interpreted as UTC calendar days.
`--until` includes the named date by using the next midnight as the exclusive
upper bound. RFC3339 timestamps are also accepted.

Optional filters:

- `--provider lob|fake`
- `--purpose recipient|return`
- `--lob-unit-cost-cents N`

The unit cost is deliberately supplied at run time because Lob pricing can vary
by plan or contract. For the first launch posture, use `5` cents/check from
`docs/address-validation-cost-launch-posture.md` unless a Lob dashboard or
contract review records a different account-specific rate. The command reports:

- total validation requests;
- approved validation snapshots;
- Lob request count;
- estimated Lob spend in USD;
- buckets by provider, purpose, local status, deliverability, correction, and
  raw provider status.

The report must not include full names or postal address lines. If an operator
needs address-level support data, use the existing validation snapshot lookup
path with appropriate support controls rather than widening this aggregate
report.

## Cost Controls

The report is read-only. It preserves the explicit-action-only validation
contract:

- no draft autosave validation;
- no reconnect, polling, or passive preview validation;
- no account-page background validation;
- no fulfillment-side hidden validation;
- no autocomplete.

Lob test mode is useful for request-shape verification. It is not proof of real
deliverability and should not be used as launch spend evidence beyond counting
the snapshots created during controlled tests.
