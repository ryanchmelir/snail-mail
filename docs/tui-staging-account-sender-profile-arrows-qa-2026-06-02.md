# TUI Staging Account Sender Profile Arrow QA - 2026-06-02

Target: `snailmail-staging`, current deployed staging build after the Account
sender-profile arrow-navigation fix landed in `main`.

Scope: narrow live SSH/TUI QA for Account sender-profile arrow navigation plus
smoke checks for adjacent structured-field behavior. No payment, provider,
fulfillment, storage, or address-decision behavior was changed.

## Live SSH Notes

- Connected to staging over SSH at an 80x24 terminal size using the existing
  disposable staging QA key and bound staging identity.
- Account opened to `account / overview` with one active Account menu focus.
- Account Settings opened the sender-profile editor through the visible
  `enter/right open` action.
- `account / sender profile` opened with focus on:

```text
name > QA Sender
```

- Pressing `down` from `name` visibly moved focus to `street 1`. This verifies
  the staging bug where `down` appeared to do nothing from the name field is no
  longer present.
- Repeated `down` moved through the structured return-address fields and reached
  `receipt email`.
- Pressing `up` moved back through structured fields, including from later
  address fields back toward earlier fields.
- Printable input stayed owned by the focused field: typing `X` in the focused
  `city` field changed `Test` to `TestX`. Backspace restored `Test`. The sender
  profile was not saved during this probe.
- Write/Sender arrow behavior still worked: `down` moved from sender name to
  receipt email, and `up` returned to sender name.
- Recipient structured fields remained visible at 80x24. `down` moved from
  recipient name to `street 1`, and `up` returned from `street 1` to name.
- Printable recipient input stayed owned by the focused field: typing `l` in
  recipient name inserted into the name field instead of invoking local or
  global navigation.

## Inconclusive Checks

- The staging QA account currently showed `No saved recipients yet`, so a real
  saved-recipient list arrow-navigation pass was not available without creating
  new persistent recipient data.
- A follow-up attempt to reach the Letter body editor through the existing
  recipient fields stalled on the remote SSH session during Recipient
  progression and then timed out. The Account arrow fix itself was already
  verified before the timeout. Treat body-editor arrow behavior as covered by
  the committed TUI interaction tests for this narrow pass, not by this live
  staging session.

## Result

Pass for the requested Account sender-profile arrow-navigation fix:

- `account / sender profile` opens on `name`;
- `down` moves from `name` into structured return-address fields;
- `up` moves back through structured fields;
- printable keys remain text input while a field is focused.

No concrete release-blocking TUI bug was found in the checked Account sender
profile path.
