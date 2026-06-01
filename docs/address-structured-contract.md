# Structured Address Contract

As of the structured-address slice, USPS/Lob addresses have a primary
fielded contract:

- `name`
- `street_1`
- `street_2` optional
- `city`
- `state`
- `postal_code`
- `country`, defaulting to `US`

Free-text address lines remain readable for legacy records, imports, and paste
helpers, but they are no longer the preferred app boundary for validation.

## Domain Shape

`domain.StructuredAddress` stores the street/city/state/postal/country fields.
`domain.RenderStructuredUSMailingAddress` is the single renderer that converts
those fields to the line-oriented `domain.Address` used by previews, rendered
artifacts, selected-address fingerprints, payment audit, and fulfillment gates.

The current line rendering is:

```text
Street 1
Street 2
City, ST ZIP
```

`street_2` is omitted when empty. The country is retained as metadata and is not
rendered into domestic USPS mailing lines.

## Persistence

Contacts now persist structured fields alongside the existing `contacts.address`
line JSON:

- `address_street1`
- `address_street2`
- `address_city`
- `address_state`
- `address_postal_code`
- `address_country`

Account return addresses now persist structured fields alongside the existing
`return_addresses.address_lines` line JSON and existing `country` column:

- `address_street1`
- `address_street2`
- `address_city`
- `address_state`
- `address_postal_code`

Legacy records with only line JSON remain valid and readable. The migration
does not rewrite historical line data. New structured saves render line JSON
through the shared renderer, and manual legacy line edits take precedence over
stale structured metadata instead of silently restoring old structured lines.

## Validation Boundary

`app.AddressValidationInput`, `app.ContactInput`, and `app.ReturnAddressInput`
accept `domain.StructuredAddress`. When structured fields are present and valid,
the app derives the line-oriented mailing address from those fields before
validation, approval matching, checkout, payment audit, rendering, or
fulfillment.

The Lob US Verification adapter sends structured input directly as Lob
component fields:

- `recipient`
- `primary_line`
- `secondary_line` when present
- `city`
- `state`
- `zip_code`

The old line parser remains only as a compatibility fallback for legacy records
that do not have structured fields. Lob test-mode fixtures still use Lob's
documented fixture values through `primary_line` plus a five-digit `zip_code`.
Arbitrary real-looking addresses checked with a Lob `test_...` key are treated
as test-mode-unverifiable, not proof of real deliverability.

## Approval And Reuse

Selected mailing-address approval semantics are unchanged. The approved selected
name/address/country and fingerprint remain the source of truth for checkout
and fulfillment gates. Saved-recipient and return-address reuse still depends on
the stored approval evidence and selected-address fingerprint; repeated review,
tab/continue, saved-recipient reuse, and Account reopening do not call Lob when
the approved selected mailing address still matches.

For `auto_continue` safe standardization, the selected mailing address is the
provider-normalized address when the provider returns one. The entered
structured fields remain preserved on the validation snapshot for audit/support.

Provider-normalized and user-entered forms remain separate in validation
snapshots. The snapshot stores the rendered structured input as the entered
mailing address and the provider-normalized mailing lines returned by the
provider.

## Operator Proof

Staging production-readiness evidence for this contract is produced by:

```sh
./snailmail-admin address validations structured-lob-proof \
  --confirm-lob-test-mode
```

The command exercises structured recipient and return-address app inputs through
the configured Lob provider, records redacted usage/provider-mode evidence, and
verifies saved-recipient plus sender-profile reuse without duplicate validation
snapshots.
