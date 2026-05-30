# TUI Account Manual QA

Use a local SSH session with an identified user so drafts, payments, and
contacts persist across reconnects.

## Account Dashboard

1. Launch the TUI and press `a`.
2. Expect the Account tab to show `account`, `address book`, `recent mail`, and
   `selected detail` sections.
3. Expect identity/access state to be visible. Invite state should read as
   unavailable until an account summary read model exists.
4. Press `tab` or right arrow.
5. Expect focus to move from `account` to `recent mail`, then `address book`, without
   leaving Account.
6. Expect the Account footer to show local actions only; `w write` and `q quit`
   should not be repeated in the footer even though those shortcuts still work.

## Order Detail

1. Create at least one checkout from Write, then return to Account with `a`.
2. Use up/down to select a recent mail row.
3. Press `enter`.
4. Expect an in-account `order detail` screen with recipient, amount, payment,
   mail status when available, address, and order id.
5. Expect no navigation to Checkout and no explanatory implementation copy.
6. Press up/down.
7. Expect the detail view to stay open while moving to the previous/next order.
8. Press right or `tab`.
9. Expect focus to move to the next Account section.
10. Reopen order detail, then press `esc`.
11. Expect to return to the recent-mail section.

## Payment Actions

1. Select an unpaid/open order in Account.
2. Expect the footer and detail to show `p continue payment`.
3. Press `p`.
4. Expect Checkout to open for that explicit payment action.
5. Expect the payment footer to show `esc account`, not `esc review`.
6. Press `esc`.
7. Expect to return to Account with recent mail/order focus intact.
8. Select a failed, canceled, or expired order.
9. Expect `p retry payment`.
10. Press `p`.
11. Expect a fresh first-party payment link and `retry payment ready`.
12. Expect `esc account`; press `esc` and confirm Account order focus returns.
13. Select a paid order.
14. Expect no `p` payment action.

## Save Recipient

1. Press `w`, enter a recipient name and full mailing address.
2. While still in recipient compose, press `ctrl+s`.
3. Expect the saved-recipient panel to show a saved status for that recipient.
4. Press `ctrl+s` again without changing the recipient.
5. Expect an `Already saved ...` status and no duplicate row in Account.
6. Press `a`.
7. Expect the recipient to appear once in Account `address book`.
8. Reconnect or start a fresh session with the same SSH identity.
9. Start Write again and navigate to recipient.
10. Expect the saved recipient to be visible without recreating it.
11. Press `tab` to focus the saved-recipient picker.
12. Expect the saved-recipient panel title/row marker and footer to show that
    the picker is focused.
13. Press `enter` on the selected saved recipient.
14. Expect name and address to populate cleanly.

## Address Book Reuse

1. Press `a`, then focus `address book` with `tab` or right arrow.
2. Use up/down to select a saved recipient.
3. Press `enter`.
4. Expect an in-account `recipient detail` screen.
5. Expect up/down to move through saved recipients while keeping detail open.
6. Expect right or `tab` to move to the next Account section.
7. Reopen recipient detail.
8. Expect `e edit in Write` and `Delete: not available` to be visible.
9. Press `u`.
10. Expect Write recipient compose to open with the selected name and address.

## Edit Recipient

1. Press `a`, focus `address book`, and select a saved recipient.
2. Press `e`.
3. Expect Write recipient compose to open with the selected name/address filled
   and footer copy showing `ctrl+s update recipient`.
4. Change the name and press `enter`.
5. Expect focus to move to the address field without reverting the changed name
   to the saved value.
6. Change the address if needed.
7. Press `ctrl+s`.
8. Expect an `Updated ...` status.
9. Return to Account and confirm the address book shows one updated row, not a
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
2. In Write recipient compose, use down arrow until the sixth saved recipient is
   selected.
3. Expect the selected recipient to remain visible, with an `↑` cue for earlier
   rows.
4. Press `a`, focus `address book`, and again select the sixth recipient.
5. Expect the selected address-book row and detail panel to remain visible.
6. Create at least six checkout attempts or sent letters.
7. In Account `recent mail`, use down arrow past the fourth row.
8. Expect the selected order to remain visible, with an `↑` cue for earlier
   rows and the selected detail updating to the same order.

## Navigation Keymap Regression

1. Start Write and land on Sender `name`.
2. Press `tab`.
3. Expect focus to move to `receipt email`, not leave Write.
4. Press `shift+tab`.
5. Expect focus to return to Sender `name`.
6. Press `tab`, then `esc`.
7. Expect focus to return to Sender `name`.
8. Press `esc` again.
9. Expect the Write welcome surface.
10. Go to the letter body and press `tab`.
11. Expect the body to stay active.
12. Press `ctrl+n`.
13. Expect Preview to open.
14. On the payment screen, expect no `enter close` footer action; quitting
    should remain explicit through `q`.

## Edge Cases

- Local session without SSH identity: Account should explain that saved
  recipients and history require an SSH key.
- No contacts: Account should show an empty address book and Write should show
  how to save a recipient.
- Duplicate save: repeated `ctrl+s` on the same normalized name/address should
  show `Already saved ...` and must not add another address-book row.
- No orders: Account should show an empty recent-mail state without hiding the
  address book.
- Narrow terminal: Account should open on the focused dashboard section, then
  `tab`/right should reveal recent mail and address book. Selected rows must stay
  visible, there should be no extra selected-detail panel, and every rendered
  line should stay within terminal width.
- Unsupported OSC 52/OSC 8 terminals: Checkout must still show a copyable
  first-party URL and keep raw provider URLs hidden until `R`.
