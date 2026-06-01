# TUI Address Validation Minimal-Keystroke Plan

Status: implemented in the TUI against the current app-layer
review/validate/approve boundary. The TUI does not classify Lob/provider
evidence; it consumes app review state, auto-continues only when the app result
is safe to use, keeps material corrections in-place, and keeps `o keep
original` hidden until the app layer exposes an explicit keep-original decision.

## Goal

Address validation should disappear from the happy path. A user who enters a
normal valid sender profile and recipient should be able to keep pressing
`tab` through Write. The TUI may check or reuse validation as part of that
progression, but it should not expose validation as the normal work.

Target customer mental model:

```text
tab continues
esc goes back
enter selects a visible decision or inserts a newline
ctrl+s saves a visible saved object
```

Validation-specific work appears only when the app says the user must decide,
edit, or retry.

## Non-Goals

- No backend, storage, provider, migration, checkout, or fulfillment changes in
  this slice.
- No TUI string-diff classification of provider results.
- No provider calls from render, preview refresh, resize, account surfaces,
  autosave, reconnect, polling, checkout creation, or fulfillment submission.
- No "send anyway" launch path for undeliverable or provider-unavailable
  states.

## Required App Contract

The TUI should consume a provider-independent app read model. Address owns the
exact shape, but the TUI needs these concepts before implementation:

- Purpose: `sender` or `recipient`.
- Input fingerprint: enough to know the result belongs to the current field
  values without exposing the full address in logs.
- State: `ready`, `checking`, `decision_required`, `blocked`, or `incomplete`.
- Selected mailing address: the address that should appear in Preview, render,
  checkout audit, and fulfillment.
- Entered address: the user's current address for display in a decision.
- Suggested address: present only when the app requires or offers a correction.
- Decision kind/reason: safe auto-use, material correction, undeliverable,
  provider unavailable, missing fields, stale result, or unsupported address.
- Allowed actions: use suggested, keep original, edit, retry.
- Copy: short customer-facing summary text for the current state.
- Validation or approval reference: opaque ID for later checkout/fulfillment
  gates.

The TUI should call app-layer commands such as "continue with sender" and
"continue with recipient." Those commands decide whether to reuse, check, auto
approve, ask for a decision, block, or advance. The TUI should not know Lob
fields, DPV footnotes, strictness policy, or storage layout.

## Sender Flow

Sender owns sender name, return address, and optional receipt email. Account
Settings remains the permanent management home, but Write must resolve the
sender profile inline when sending needs it.

### Happy Path

Footer:

```text
tab continue | ctrl+s save profile | esc back
```

Behavior:

1. `tab` moves through sender fields while the user is still editing ordinary
   field order.
2. `tab` from the final sender field calls the app "continue with sender"
   boundary.
3. If the saved sender profile has current reusable evidence, continue to
   Recipient without a provider call.
4. If the return address is complete and unchecked, show `checking return
   address...` and wait for the app result.
5. If the app returns safe/no-decision-needed, apply the selected sender
   profile address from the read model and continue to Recipient.

The old ordinary flow of `ctrl+v check address`, `ctrl+y use address`, then
`tab` should disappear from the happy path.

### Material Correction

Stay on `write / sender`.

Copy pattern:

```text
Return address needs a choice.

You entered:
...

Suggested:
...
```

Footer:

```text
enter use suggested | o keep original | e edit | esc back
```

Rules:

- `enter` is valid only because a visible decision is focused.
- `o keep original` appears only when the app says it is allowed.
- `e edit` returns focus to the return-address field and clears the visible
  decision state when the field changes.
- Choosing an option calls the app decision boundary, applies the returned
  selected sender address, then continues when safe.

### Blocked Or Incomplete

Stay on `write / sender`.

Examples:

```text
Return address is missing a city or ZIP.
```

```text
Return address could not be checked. Try again or edit before continuing.
```

Footer:

```text
ctrl+r retry | edit return address, then tab | esc back
```

`ctrl+r retry` appears only when the app result says retry is valid. The return
address field remains focused and editable, so typing immediately corrects the
problem and clears the stale blocked state. Printable keys such as `r` must
continue editing text rather than becoming local actions.

## Recipient Flow

Recipient owns recipient name, recipient address, and the saved-recipient
picker.

### Happy Path

Footer on manual fields:

```text
tab continue | right saved recipients | ctrl+s save recipient | esc back
```

Behavior:

1. `tab` from recipient name focuses recipient address.
2. `tab` from recipient address calls the app "continue with recipient"
   boundary.
3. A saved recipient with current reusable validation metadata continues to
   Letter without a provider call.
4. A complete manual recipient checks once, shows `checking address...`, and
   continues to Letter only when the app says no user decision is required.
5. Repeated `tab` while the same check is in flight should not create another
   command or visible duplicate request. The TUI can suppress duplicate pending
   commands for the same local fingerprint, but durable/provider dedupe belongs
   in the app layer.

The old ordinary flow of Preview `v check address`, `y use address`, then
`tab review` should disappear from the happy path.

### Saved-Recipient Picker

The existing explicit focus rule remains:

- Saved recipients are visible without being active.
- Right arrow enters the saved-recipient picker.
- Left/esc returns to the manual field.
- `enter use recipient` applies the focused saved recipient.
- Printable characters never move focus while a text field is active.

After applying a saved recipient, the next `tab` from the address field should
reuse metadata or run the same app "continue with recipient" boundary.

### Material Correction

Stay on `write / recipient`.

Copy pattern:

```text
Address needs a choice.

You entered:
...

Suggested:
...
```

Footer:

```text
enter use suggested | o keep original | e edit | esc back
```

Rules match Sender:

- `o keep original` is hidden unless allowed by the app decision.
- `enter` applies only the visible suggested-address decision.
- `e edit` returns to the recipient address field and clears the decision state
  on edit.
- The TUI applies only the selected mailing address returned by the app.

### Blocked Or Incomplete

Stay on `write / recipient`.

Examples:

```text
Recipient address is missing a ZIP.
```

```text
Address cannot be mailed. Edit it before payment.
```

```text
Address check is unavailable. Try again before payment.
```

Footer:

```text
ctrl+r retry | edit address, then tab | esc back
```

`ctrl+r retry` appears only when the app result says retry is valid. The
recipient address field remains focused and editable, so typing immediately
corrects the problem and clears the stale blocked state. Printable keys such as
`r` must continue editing text rather than becoming local actions.

No launch copy should imply the user can continue to payment with an
undeliverable or unavailable recipient address.

## Preview Flow

Preview becomes confirmation, not the normal validation workspace.

Preview should show:

- final selected sender profile state;
- final selected recipient address;
- address check confirmation for both gates;
- price, pages, reference, and print preview.

Normal footer when all gates are satisfied:

```text
left/right page | up/down scroll | tab review | esc edit
```

Preview should not normally show:

- `v check address`;
- `y use address`;
- `ctrl+v check address`;
- `ctrl+y use address`;
- validation/provider terminology.

If a gate somehow becomes stale before Preview, Preview should stay read-only
and give explicit edit actions instead of using `tab` to jump backward:

```text
Recipient address changed after its check.
```

Footer:

```text
e edit recipient | s edit sender | esc edit
```

The exact edit keys can be refined, but they must be explicit and visible.

## Review And Payment

Review should only be reachable after Sender and Recipient gates are satisfied.
It should not run validation and should not surprise the user with a correction
decision.

Payment behavior does not change in this slice. Payment remains contextual to
the reviewed draft/order. Checkout and fulfillment gates should later consume
the app-selected mailing address and approval evidence, not TUI-local state.

## State Ownership

The TUI may own:

- focus state;
- pending visual state for a currently submitted app command;
- a local in-flight key to avoid dispatching repeated `tab` commands while a
  response is pending;
- the last app decision read model for rendering the current step.

The TUI must not own:

- provider result classification;
- safe-standardization rules;
- Lob strictness policy;
- durable validation dedupe;
- selected mailing address truth;
- checkout or fulfillment gate truth.

## Footer Rules

- Show one forward path.
- Show decision actions only while a decision is visible.
- Hide `keep original` unless allowed.
- Hide retry unless retry is valid.
- Hide validation work keys on Preview in the normal flow.
- Keep `ctrl+s` scoped to saving the sender profile or saved recipient.
- Keep printable one-letter actions away from focused text fields.

## Automated Test Coverage

Implemented interaction coverage includes:

- `tab` from final Sender field calls the sender continue boundary.
- Ready saved sender profile advances to Recipient without provider calls.
- Complete unchecked Sender shows checking, applies auto decision, and
  advances.
- Material Sender correction stays on Sender and renders `enter use suggested`;
  `o keep original` appears only when allowed.
- Undeliverable/unavailable Sender stays on Sender and does not advance.
- `tab` from recipient name focuses address.
- `tab` from recipient address calls the recipient continue boundary.
- Saved checked recipient advances to Letter without provider calls.
- Complete unchecked Recipient shows checking, applies auto decision, and
  advances.
- Repeated `tab` while checking does not dispatch duplicate continue/check
  commands.
- Material Recipient correction stays on Recipient and supports suggested,
  allowed-original, and edit paths.
- Undeliverable/unavailable Recipient stays on Recipient and does not advance.
- Editing recipient or sender fields clears stale visible decisions.
- Preview for a satisfied draft shows final selected addresses and `tab review`.
- Preview does not advertise `v check address`, `y use address`,
  `ctrl+v check address`, or `ctrl+y use address` in the happy path.
- Preview stale-gate states show explicit edit actions and do not jump backward
  on `tab`.
- Printable field keys such as `v`, `y`, `o`, `e`, `r`, `s`, and `l` enter text
  while a text field is focused.

## Manual QA Plan

Use this after deploying the minimal-keystroke TUI flow:

1. Ready sender profile plus checked saved recipient: `enter`, `tab` through
   Sender, `tab` through Recipient, type body, `tab` Preview. Expect no
   validation-specific keys.
2. New valid sender and recipient: `tab` runs checks once per address and
   advances automatically after safe results.
3. Material correction: stay on the same step and choose `enter use suggested`.
   Repeat with `o keep original` only for an app-allowed case.
4. Undeliverable recipient: stay on Recipient; no payment/review path appears.
5. Provider unavailable: stay on Sender/Recipient with edit/retry copy.
6. Repeated `tab` while checking: no duplicate visible request and no repeated
   provider call in usage logs.
7. Preview: verify final selected sender and recipient address match the render
   preview and review/payment audit.

## Implemented Sequence

1. Replace preview-centered recipient validation actions with app continue
   boundary calls from Recipient.
2. Replace sender `ctrl+v`/`ctrl+y` progress dependency with app continue
   boundary calls from Sender.
3. Render material decision states inside Sender/Recipient.
4. Convert Preview into final confirmation of selected address state.
5. Update Account/manual QA docs and automated tests.
