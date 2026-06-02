# TUI Staging Launch QA - 2026-06-01

Target: `snailmail-staging`, Fly release v26, source `3c2ab23`.

Scope: hydration after launch, first-send sender profile state, 80x24
structured fields, blocked address editing, paid/waiting payment surfaces, and
the new structured-field arrow key behavior.

## Notes

- Connected to staging over SSH at 80x24 using an existing disposable staging
  key. The current one-time invite was already consumed, so this pass reused the
  existing QA account rather than creating a fresh user.
- After the splash/welcome screen, the Write welcome surface immediately showed
  the saved sender profile without opening Account first: sender name present,
  return address ready, and receipt email visible.
- The receipt email saved from the first Write sender step persisted across
  reconnect (`qa-launch@example.test`).
- Sender and Recipient structured fields were visible and usable at 80x24. The
  focused field and enough surrounding context stayed on screen.
- A Lob test-mode blocked recipient address stayed on `write / recipient` with
  the ZIP field focused and editable. Typing printable shortcut-looking
  characters entered text into the field rather than navigating.
- Account paid state showed paid mail as `paid, not queued yet`, and the order
  detail exposed no retry or continue-payment action.
- A fresh waiting-payment state was not recreated in this v26 pass because the
  available one-time invite had already been consumed. Existing launch QA
  expectations for waiting payment were not changed by this slice.

## Arrow-Key Behavior

- In Sender/Recipient structured single-line fields, `down` moves to the next
  field and `up` moves to the previous field.
- Missing required fields keep focus on that exact field with clear copy.
- In the saved-recipient picker, `up/down` continue to move through saved
  recipients.
- In the letter body, `up/down` remain multiline editor movement rather than
  Write step navigation.
- Printable keys remain owned by focused text fields.
