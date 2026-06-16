# TUI Theme Manual QA

The TUI uses semantic color roles instead of screen-local gray values. Theme
selection is controlled by:

```sh
SNAILMAIL_TUI_THEME=auto|dark|light
```

Default is `auto`, which uses terminal background detection. Use explicit
`dark` or `light` when validating readability on a known terminal background.

## Semantic Roles

- normal text
- value text
- labels
- muted/help text
- disabled/unavailable text
- borders/dividers
- focus/active accents
- section titles
- nav active/inactive
- shortcuts/key hints
- success/checked
- warning
- error

The red stamps.sh accent remains reserved for active focus and primary
orientation. Success, warning, error, paid, checked, blocked, provider, payment,
and fulfillment states use their own semantic roles.

## Recorded Render Proof

Screenshots are environment-specific for SSH TUIs, so this slice records a
text-render proof in automated tests:

```sh
go test ./internal/tui -run TestTUITheme -count=1
```

The proof renders representative screens in truecolor for both explicit light
and dark themes:

- Splash / Write entry
- Write / Sender
- Write / Recipient
- Letter editor
- Review
- Payment
- Account / Profile
- Account / Address Book delete confirmation

The light proof asserts that readable light-palette foregrounds are emitted and
that dark-theme near-white foregrounds do not appear in light mode.

## Manual Checklist

1. Open an 80x24 dark terminal and run with `SNAILMAIL_TUI_THEME=dark`.
2. Walk Write entry, Sender, Recipient, Letter, Review, Payment, Account
   Profile, Account Address Book, Letters, Identity, saved-recipient edit, and
   delete confirmation.
3. Confirm focused fields, values, labels, inactive nav, and footer shortcuts
   are readable without overpowering the active focus.
4. Open an 80x24 light terminal and run with `SNAILMAIL_TUI_THEME=light`.
5. Repeat the same screens.
6. Confirm no customer-facing copy, labels, values, or key hints render as
   near-white on white.
7. Confirm disabled/unavailable text is subdued but still legible.
8. Confirm checked/success, warning, and error states are distinguishable from
   the red focus accent.
