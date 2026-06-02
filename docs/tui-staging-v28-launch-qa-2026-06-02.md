# TUI Staging Launch QA - 2026-06-02

Target: `snailmail-staging`, Fly release v28.

Scope: finalized address flow launch-path QA, structured-field navigation,
payment/account paid state, and customer-facing copy audit.

## Live SSH Notes

- Connected to staging over SSH at the default 80x24-style terminal size using
  the existing disposable staging QA key. The one-time invite is bound to that
  identity, so this pass reused the existing QA account rather than creating a
  fresh first-send user.
- After the splash/welcome screen, the Write welcome surface immediately showed
  the saved sender profile without opening Account first: sender name present,
  return address ready, and receipt email visible.
- The saved receipt email remained visible across reconnect
  (`qa-launch@example.test`).
- Sender field navigation was usable at the default terminal size: `down` moved
  from sender name to receipt email, and `up` returned to sender name.
- Recipient structured fields stayed visible at the default terminal size.
  `down` moved from recipient name to street 1, and `up` returned to recipient
  name.
- Printable field input stayed owned by the focused field: typing `l` in the
  recipient name field inserted text instead of triggering local navigation.
- A deliverable fixture continued from Recipient to Letter with `tab` from ZIP,
  with no extra validation/check/use keystroke.
- Reconnect returned to the launch/write surface with a clear saved sender
  profile summary and no noisy draft/autosave copy.
- Account overview, recent mail, and order detail remained customer-facing:
  paid mail showed `paid` plus `paid, not queued yet`, and paid orders exposed no
  retry, continue-payment, backup-link, or checkout action.

## Fixture Coverage Note

A clean live pass for correction, undeliverable, and provider-unavailable
fixtures was not completed in this session because the only available staging
identity recovered prior draft data and the invite would not permit a fresh key.
The TUI interaction tests for this slice continue to cover those exact states:
material corrections stay on Sender/Recipient, `enter` uses the suggested
address, typing edits immediately, blocked/unavailable results keep fields
editable, and Preview does not show unresolved suggested addresses.

## Copy Audit

- Replaced the Recipient side-panel phrase `checked before checkout` with
  `checked before payment`.
- Replaced the Letter page phrase `plain text rendered to an immutable print
  preview` with `Plain text becomes a print-ready letter.`
- No visible `USPS-compatible`, raw provider wording, or hidden address
  acceptance surfaced during the checked staging screens.
