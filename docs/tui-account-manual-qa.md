# TUI Account Manual QA

Use a local SSH session with an identified user so drafts, payments, and
contacts persist across reconnects.

## Account IA

1. Launch the TUI and press `a`.
2. Expect Account to open on a single active menu focus. Wide terminals show a
   left Account menu and a right content area; compact terminals show the
   selected menu item above the content.
3. Expect the menu to contain `profile`, `address book`, `letters`, and
   `identity`.
4. Expect Account to open on `profile`, showing sender name, return-address
   status, and contact email.
5. Press up/down or `tab`/`shift+tab`.
6. Expect only the Account menu selection to move. The content area should
   change to match the selected section, but saved-recipient and letter rows
   should not show an active row cursor until the section is opened.
7. Stop on `profile`, `address book`, or `letters`; expect the footer to show
   `enter/right open`.
8. Stop on `identity`; expect useful read-only SSH/local session state and no
   `not editable yet` copy.
9. Expect the Account footer to show local actions only; `w write` and `q quit`
   should not be repeated in the footer even though those shortcuts still work.

## Order Detail

1. Create at least one checkout from Write, then return to Account with `a`.
2. Use up/down or `tab` to select `letters` in the Account menu.
3. Press `enter` or right arrow.
4. Expect focus to enter the letters list. Only the active order row should
   show the strong selection cursor.
5. Use up/down to select a letter row.
6. Press `enter`.
7. Expect an in-account `order detail` screen with recipient, amount, payment,
   mail status when available, address, and a short `mail_...` reference.
8. Expect no navigation to Checkout and no explanatory implementation copy.
9. Expect no raw payment row ID, user ID, draft ID, artifact hash, or provider
   status string on the normal Account surface.
10. Press up/down.
11. Expect the detail view to stay open while moving to the previous/next order.
12. Press `esc` or left arrow.
13. Expect to return to the letters list.
14. Press `esc` or left arrow again.
15. Expect to return to the Account menu with `letters` still selected.

## Payment Actions

1. Open Account, select `letters`, and press `enter` or right arrow.
2. Select an unpaid/open order.
3. Expect the footer and detail to show `p continue payment`.
4. Press `p`.
5. Expect Payment to open for that explicit payment action.
6. Expect an unpaid/open order to say `Waiting for payment` and `Open the
   payment link...`; do not expect `Payment received`, paid-mail edit lock copy,
   or mail-status copy until trusted payment status is paid.
7. Expect the payment footer to show `esc account`, not `esc review`.
8. Press `esc`.
9. Expect to return to Account with letters/order focus intact.
10. Select a failed, canceled, or expired order.
11. Expect `p retry payment`.
12. Press `p`.
13. Expect a fresh first-party payment link and `retry payment ready`.
14. Expect `esc account`; press `esc` and confirm Account order focus returns.
15. Select a paid order.
16. Expect letters to show `paid` plus `mailing not started` when the
    letter is paid but has not entered the mailing queue.
17. Expect no `p` payment action and no payment link.
18. Open the paid order detail.
19. Expect `Payment: paid` and `Mail: mailing not started`; do not expect
    `Action: p`, `p continue payment`, `p retry payment`, or `Payment link`.
20. Return to the Account menu, select `profile`, `address book`, or
    `identity`, and confirm no payment action appears.

## Save Recipient

1. Press `w`, enter a recipient name and fill the structured address fields:
   street 1, optional street 2, city, state, and ZIP. Country should stay hidden
   and default to `US`.
2. While still in recipient compose, press `ctrl+s`.
3. Expect the saved-recipient panel to show a saved status for that recipient.
4. Press `ctrl+s` again without changing the recipient.
5. Expect an `Already saved ...` status and no duplicate row in Account.
6. Press `a`.
7. Expect the recipient to appear once in Account `address book`.
8. Reconnect or start a fresh session with the same SSH identity.
9. Start Write again and navigate to recipient.
10. Expect the saved recipient to be visible without recreating it.
11. Press right arrow to focus the saved-recipient picker.
12. Expect the saved-recipient panel title/row marker and footer to show that
    the picker is focused.
13. Press `enter` on the selected saved recipient.
14. Expect name and address fields to populate cleanly, with focus on the ZIP
    field so `tab` can check/reuse the saved address and continue.
15. Repeat with focus on any recipient address field: right arrow should enter
    the saved-recipient picker, and left arrow or `esc` should return to that
    same address field without applying a recipient.

## Structured Address Entry

1. Start Write and continue to `write / sender`.
2. If the sender profile is missing, expect a compact terminal form with
   `name`, `street 1`, `street 2 opt`, `city`, `state`, `ZIP`, and
   `email`. Do not expect a multiline address blob.
3. Press `tab` with an empty sender name.
4. Expect focus to stay on `name` with clear missing-field copy.
5. Fill the sender name, then press `tab` through street 1, optional street 2,
   city, state, ZIP, and email.
6. Repeat the same field movement with `down`; expect it to move to the next
   single-line structured field. Press `up`; expect it to move to the previous
   structured field without leaving Write.
7. Leave a required field empty and press `tab` or `down`.
8. Expect focus to stay on that exact field. `street 2` is the only optional
   address field.
9. Complete the sender return address and press `tab` from email.
10. Expect the app to check/reuse the return-address validation and continue
    only when safe.
11. In `write / recipient`, repeat the same field flow: name, street 1,
    optional street 2, city, state, ZIP.
12. Use `down` and `up` in recipient structured fields as previous/next field
    navigation. In the saved-recipient picker, expect `up/down` to keep moving
    through saved recipients instead.
13. Press printable shortcut-looking letters such as `a`, `c`, `e`, `l`, `r`,
    or `w` while a structured field is focused.
14. Expect those letters to type into the field, not trigger navigation.
15. Press `tab` from ZIP once all required recipient fields are present.
16. Expect the app to check/reuse recipient validation and continue to the
    letter body only when safe.
17. In the letter body, expect `up/down` to stay with the multiline editor
    rather than move Write steps.
18. In Review, expect the selected sender/recipient address to render in
    normal letter format:
    street line, optional unit line, then `City, ST ZIP`.

## Launch Path Recovery

1. Open the TUI in a default macOS Terminal-sized window, about 80x24.
2. Start a first letter with no saved sender profile.
3. Expect the active sender field, the structured return-address fields, and
   surrounding sender-profile context to remain visible without requiring a
   taller terminal.
4. Fill sender name, return address, and `email`.
5. Press `ctrl+s` while focus is on the email field.
6. Expect the saved sender profile to include the visible email; do not
   expect this save to run an address check.
7. Press `tab` from email.
8. With the Lob test-mode deliverable fixture, expect the return address to be
   checked or reused once and continue to Recipient without an extra accept key.
9. In Recipient, confirm the default-sized terminal shows name plus compact
   address fields. Fill the deliverable fixture and press `tab` through ZIP.
10. Expect safe validation to continue to the letter body without normal
    `v check`, `y use`, or `enter use suggested` steps.
11. Repeat with correction, undeliverable, and provider-unavailable fixtures.
12. For correction, expect to stay on the same step with
    `enter use suggested` and editable fields. For undeliverable or unavailable
    results, expect the relevant structured field to remain editable
    immediately; type a correction without first pressing `e`.
13. Create an unpaid payment, close the terminal, and reconnect with the same
    SSH identity.
14. In Account letters, expect the open order to expose
    `p continue payment`, and expect Payment to show waiting payment copy.
15. Edit a local letter and reconnect without creating payment.
16. Expect normal surfaces to keep draft/autosave quiet. There is no visible
    draft resume/discard workflow until the app exposes that read model, so the
    TUI should not imply draft recovery is product-ready.
17. Complete payment and reconnect again.
18. Expect Payment and Account to show paid state, and expect no retry,
    continue-payment, backup-link, or copy-payment controls on the paid order.

## Address Book Reuse

1. Press `a`, then select `address book` in the Account menu.
2. Press `enter` or right arrow.
3. Expect focus to enter the saved-recipient list. Only the active recipient row
   should show the strong selection cursor.
4. Use up/down to select a saved recipient.
5. Press `enter`.
6. Expect an in-account `recipient detail` screen.
7. Expect up/down to move through saved recipients while keeping detail open.
8. Press `esc` or left arrow.
9. Expect to return to the address-book list.
10. Press `esc` or left arrow again.
11. Expect to return to the Account menu with `address book` still selected.
12. Reopen recipient detail.
13. Expect `e edit saved recipient`, `x delete saved recipient`, and
    `u start a letter` to be visible.
14. Press `e`.
15. Expect `account / address book / edit`, with fields for name, street 1,
    optional street 2, city, state, and ZIP. Expect no navigation to Write.
16. Change the name or address and press `esc`.
17. Expect to return to the Account address book without mutating the saved
    recipient or showing stale `Editing ... ctrl+s updates.` copy.
18. Reopen edit, change a field, and press `ctrl+s`.
19. Expect the saved recipient to update and stay in Account address book or
    recipient detail.
20. Press `x` or delete/backspace.
21. Expect confirmation copy: `Delete [name]?` and `This removes the saved
    recipient only. Past letters are unchanged.`
22. Press `esc`.
23. Expect the saved recipient to remain.
24. Start delete again and press `enter`.
25. Expect the saved recipient to be removed and Account to return to address
    book with a sane selection.
26. Select another saved recipient and press `u`.
27. Expect Write recipient compose to open with the selected name and address.

## Saved Recipient Address Checks

1. Use a saved recipient in Write.
2. Expect the saved recipient to fill the structured recipient fields.
3. If the recipient was just created with `ctrl+s`, expect that saved row to be
   the active source for this draft.
4. Press `tab` from the recipient ZIP field.
5. Expect the app to reuse an existing checked saved-recipient address without a
   provider call, or run one address check if no reusable metadata exists.
6. If a suggested address appears, expect to stay on `write / recipient` with
   `enter use suggested` and editable fields; press `enter` only when the
   suggested address is the intended mailing address. To edit instead, type
   directly in the focused field.
7. If the address is undeliverable or unavailable, expect to stay on
   `write / recipient` with the relevant structured address field still
   editable. Type a correction immediately; do not expect to press `e` first.
   If retry is available, expect `ctrl+r retry` because printable `r` must
   still type into the address.
8. Expect the resolved address to continue to the letter body, then Review
   should show only final state such as `Address check: Address checked`,
   `Address check: Address standardized for mailing`, or
   `Address check: Address updated for this letter`.
9. Return to Account or the saved-recipient picker.
10. Expect the saved recipient metadata to show `address check: checked` when the
    app-approved address still matches the active saved recipient; do not expect
    a second inline `checked` suffix on the address line.
11. Manually type into any recipient field after applying or saving a saved
    recipient.
12. Expect that edit to clear the active saved-recipient mutation link; checking
    the edited address should not mutate the saved row unless the user saves or
    updates it again.
13. Start a new letter and use the same saved recipient.
14. Expect `tab` from recipient ZIP to reuse the checked state
   without another provider call.
15. Edit that saved recipient.
16. Expect changed name/address data to lose the checked state until it is
    checked again.

## Edit Recipient

1. Press `a`, open `address book`, and select a saved recipient.
2. Press `e`.
3. Expect Write recipient compose to open with the selected name and structured
   address fields filled, with footer copy showing `ctrl+s update recipient`.
4. Change the name and press `enter`.
5. Expect focus to stay on the name field without reverting the changed name to
   the saved value.
6. Press `tab`.
7. Expect focus to move to street 1.
8. Change any structured address field if needed.
9. Press `ctrl+s`.
10. Expect an `Updated ...` status.
11. Return to Account and confirm the address book shows one updated row, not a
   duplicate.

## Delete Recipient

Deletion is not wired in the TUI because there is no app/storage contact-delete
contract yet. The required backend contract is:

- `ContactService.DeleteContact(ctx, userID, contactID)`.
- `storage.Store.DeleteContact(ctx, userID, contactID)`.
- Memory and Postgres implementations that verify ownership.
- Storage/app contract tests for successful delete, wrong-user rejection, and
  idempotent not-found behavior.

## Over-Capacity Lists

1. Save at least six recipients for the same SSH account.
2. In Write recipient compose, press right arrow to focus saved recipients, then
   use down arrow until the sixth saved recipient is selected.
3. Expect the selected recipient to remain visible, with an `↑` cue for earlier
   rows.
4. Press `a`, select `address book` in the Account menu, and press `enter` or
   right arrow.
5. Select the sixth recipient.
6. Expect the selected address-book row to remain visible, with an `↑` cue for
   earlier rows and no competing selected row in another Account section.
7. Create at least six checkout attempts or sent letters.
8. In Account, return to the menu, select `letters`, and press `enter` or
   right arrow.
9. Use down arrow past the fourth row.
10. Expect the selected order to remain visible, with an `↑` cue for earlier rows
   and no separate selected-detail panel.

## Navigation Keymap Regression

1. Start Write and land on Sender `name`.
2. If the saved sender profile is ready, press `tab`.
3. Expect focus to move to `email`, not leave Write.
4. If the sender profile is missing, unchecked, or stale, press `tab`.
5. Expect focus to move to the promoted return-address field inside `write /
   sender`; `tab` then moves to `email`.
6. Press `esc`.
7. Expect focus to move back through the active sender fields without leaving
   Write; the footer should not advertise `shift+tab` or `ctrl+n` duplicates.
8. Press `esc` until the Write welcome surface appears.
9. Go to the recipient name field and press `enter`.
10. Expect focus to stay on the name field. Press `ctrl+n`.
11. Expect focus to still stay on the name field. Press `tab`.
12. Expect focus to move to recipient street 1. `tab` moves through street 1,
    optional street 2, city, state, and ZIP; `enter` should not progress the
    flow or insert a newline in these single-line fields.
13. Press `down` and `up` in the structured sender/recipient fields.
14. Expect them to move to the next or previous single-line field. Press
    `ctrl+n` in any recipient address field.
15. Expect focus to stay on the address field. Press `tab`.
16. For an undeliverable or provider-unavailable result, expect the address
    field to remain editable. Type normally and confirm printable action keys
    like `r`, `e`, and `l` enter text instead of stealing focus. If retry is
    available, use `ctrl+r`.
17. Go to the letter body and press `enter`.
18. Expect a newline in the body. Press `up/down`; expect normal multiline
    editor movement, not field/step navigation. Press `ctrl+n`.
19. Expect to stay in the body. The footer should not advertise `ctrl+s save`
    while draft recovery/resume/discard is not a visible workflow. Press `tab`.
20. Expect Review to open after the recipient address has already been checked
    or resolved. Review should not advertise `v check address`,
    `y use address`, or show unresolved suggested-address decisions.
21. `enter` on Review should create/open payment. `ctrl+n` should not progress.
22. On the payment screen, expect no `enter close` footer action; `esc` should
    explain where it returns and that changing the letter creates a fresh payment
    link.

## Sender Profile

1. Start Write with no saved return address.
2. Expect the welcome surface to show `sender profile`, not Account identity,
   saved-recipient, or letters status.
3. Press `enter`.
4. Expect `write / sender` to show only the current step, not the full future
   Write flow.
5. Enter sender name, structured return-address fields, and optional email.
6. Expect the sender profile panel to say there is one saved sender profile for
   outgoing mail, and that saving defaults is separate from checking the return
   address.
7. Press `ctrl+s`.
8. Expect the profile to save without running an address check. In Account
   Settings, this action should read `ctrl+s save profile`.
9. Press `tab` to move to email, then `tab` again.
10. Expect Write to check or reuse the return address before leaving Sender.
    A safe result continues to Recipient. A suggested return address stays on
    `write / sender` with `enter use suggested` and editable fields. To edit
    instead, type directly in the focused field.
11. If the return address is blocked or unavailable, expect to stay on
    `write / sender` with the return-address field still editable. Type a
    correction immediately; do not expect to press `e` first. If retry is
    available, expect `ctrl+r retry`.
12. Account Profile may still expose explicit maintenance actions such as
    `ctrl+v check address` and `ctrl+y use address`; ordinary Write progress
    should not require those keys.
13. Reconnect or start a fresh session with the same SSH identity.
14. Start Write again.
15. Expect sender name, return address, and email defaults to load from
    the saved sender profile, with Account Profile still available as the
    permanent management home.

## Sender Profile Email

1. Save a sender profile with email `profile@example.test`.
2. Start a draft and change the Write email to
   `draft-only@example.test`.
3. Open Account Profile.
4. Expect the profile summary and editor to show `profile@example.test`, not
   the draft-only receipt.
5. Press `ctrl+s save profile` without editing the default receipt.
6. Expect the saved sender profile default receipt to remain
   `profile@example.test`.
7. Edit the Account Profile contact email to `new-profile@example.test` and save.
8. Expect the active draft receipt to remain `draft-only@example.test`; the new
   default receipt should be used only as a default for a future draft.

## Customer Copy Regression

1. Open the Write welcome screen.
2. Expect the summary to describe the current `letter` as empty, in progress,
   or ready for review. Do not expect draft/autosave recovery copy because
   resume/discard is not a visible workflow yet.
3. Complete Write sender, recipient, and letter body, then press `tab`.
4. Expect Review to show `write / review`, explain that the user is confirming
   mail details before payment, and include sender/return, recipient/address,
   address check state, pages, price, and the short `mail_...` reference.
5. Expect Review to be confirmation-only for address state. Do not expect
   `v check address`, `y use address`, `validate`, `approve`, unresolved
   `Suggested address`, `Print preview`, `Artifact`, `Bytes`, `Hash`, raw
   artifact ID, or long provider ID.
6. Create a payment.
7. Expect the payment screen to show the first-party payment link, `Payment:
   waiting`, and `Reference: mail_...`.
8. Expect no `Exact PDF preview`, `/preview`, `top gap`, or `mailing window`
   copy in the terminal Payment screen. Stripe Checkout owns Letter Preview.
9. Expect the payment screen to show `Payment: waiting` and `Reference:
   mail_...`, not `Provider`, raw provider status, or `Stored` payment ID.
10. Expect fallback payment actions to say `backup link`, not `raw provider`.
11. After payment succeeds, expect `Payment received`, `Payment: paid`, and a
    clear mail state such as `Mail: mailing not started` plus explanatory copy
    to contact support with the mail reference if it does not update.
12. On paid Payment screens, expect no payment link, backup link, copy action,
    continue payment action, or retry payment action.
13. Expect the payment screen to say where `esc` returns. From Review-origin
    payment, it should say edits happen in Review and changes require a fresh
    payment link.
14. Expect review and payment footers to stay focused on local
    actions; `q` should still quit from those screens, but `q quit` should not
    be repeated in the local footer.
15. Press `a` and check Account profile and identity.
16. Expect identity to read like a customer state, such as `signed in`, and
   expect no `user_...`, `draft_...`, `autosave`, or `draft id` copy.
18. Edit a letter while connected.
19. Expect autosave to remain invisible in the footer; do not expect `saved`,
   `draft`, `autosave`, or a draft ID unless a future resume/discard workflow is
   visible.

## Edge Cases

- Local session without SSH identity: Account should explain that saved
  recipients and history require an SSH key.
- No contacts: Account should show an empty address book and Write should show
  how to save a recipient.
- Duplicate save: repeated `ctrl+s` on the same normalized name/address should
  show `Already saved ...` and must not add another address-book row.
- No orders: Account should show an empty letters state without hiding the
  address book.
- Narrow terminal: Account should open on the menu-selected profile. Up/down
  or `tab`/`shift+tab` should cycle the compact menu label through profile,
  address book, letters, and identity. `enter`/right should open profile,
  address book, or letters. Selected rows must stay visible, there should be
  no extra selected-detail panel, and every rendered line should stay within
  terminal width.
- Unsupported OSC 52/OSC 8 terminals: Payment must still show a copyable
  first-party URL and keep provider URLs hidden behind the `R backup link`
  action.
