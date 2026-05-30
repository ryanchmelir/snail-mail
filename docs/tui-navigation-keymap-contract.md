# TUI Navigation And Keymap Contract

This document defines the intended navigation model for the `stamps.sh` TUI.
The goal is a terminal-native app that feels predictable after two screens:
global keys are few, local actions are visible, and payment actions only appear
when the focused object can actually perform them.

## Principles

- The footer is a contract, not a help dump. It shows valid actions for the
  current focus only.
- Printable characters belong to focused text fields. Global one-letter
  commands win only when no editable field has focus.
- `enter` activates or advances. `tab` moves focus. `ctrl+s` saves. These
  meanings should not drift by screen.
- Payment is contextual to a draft, order, or payment attempt. It is not a
  global cart.
- Details stay in their product area. Account order detail stays in Account;
  payment opens only from an explicit payment action.

## Global Navigation

Only `ctrl+c` is a hard interrupt that always wins everywhere. The rest of the
global navigation model is app-level: it applies on non-editing screens, or
through explicit control keys while a field is focused.

Hard-global keys:

| Key | Meaning | Notes |
| --- | --- | --- |
| `ctrl+c` | quit immediately | Always wins, including while editing. |
| `esc` | back, close detail, or leave current surface | Wins over field text entry because it is not printable. In a detail view, returns to the parent section. In Write, returns to the previous step. |

App-level global keys:

| Key | Meaning | Notes |
| --- | --- | --- |
| `w` | Write | Only when no editable field has focus. Starts/resumes Write. After a sent letter, starts a fresh draft. |
| `a` | Account | Only when no editable field has focus. Opens Account dashboard. |
| `q` | quit | Only on non-editing screens. In fields and the letter editor, `q` is text. |

Reserved top-level keys:

| Key | Reserved For | Contract |
| --- | --- | --- |
| `w` | Write | Opens the compose/review flow when not editing text. |
| `a` | Account | Opens account dashboard when not editing text. |
| `p` | Payment action | Contextual only. Never a global tab. |
| `c` | Not reserved | Do not use as global checkout. It may be typed into fields. |
| `q` | Quit | Non-editing only. |

Field consumption rules:

- When a text input or textarea is focused, printable characters are field
  input. This includes `a`, `c`, `w`, `q`, `p`, `e`, `u`, and `s`.
- Global navigation wins while editing only for non-printable control keys:
  `ctrl+c`, `esc`, `tab`, `shift+tab`, `ctrl+n`, `ctrl+p`, and valid save
  chords such as `ctrl+s`.
- Bare one-letter actions such as `w`, `a`, `p`, `u`, or `e` are never allowed
  to steal focus from an active text field.

## Checkout And Payment Product Model

Checkout is not a true top-level tab. Payment is a contextual step attached to
one of these objects:

- the current completed draft after preview/review;
- an open payment attempt for the current draft;
- an unpaid Account order;
- a failed, expired, or canceled Account order that can be retried.

Use the word `payment` in app navigation and footer actions. `checkout` is an
implementation concept tied to Stripe or the web bridge. User-facing labels
should prefer:

- `p continue payment` for open unpaid attempts;
- `p retry payment` for failed, expired, or canceled attempts;
- `p payment` only when the current draft has one clear active payment session;
- no payment action for paid orders, saved recipients, dashboard sections, or
  unrelated Account state.

The top nav should not show an always-available `c checkout` tab. Preferred
navigation:

| State | Top/Nav Treatment | Footer Treatment |
| --- | --- | --- |
| Editing or reviewing a draft with no payment attempt | Write and Account only | `enter review` or `enter payment` when the draft is complete and focused on the relevant review step. |
| Current draft has an active unpaid payment attempt | Show a contextual `p payment` affordance if no field is editing | `p continue payment`, plus copy/refresh actions on the payment surface. |
| Account dashboard or saved recipient focus | No payment nav | No payment action. |
| Account unpaid order focus | No global checkout nav | `p continue payment`. |
| Account failed/expired/canceled order focus | No global checkout nav | `p retry payment`. |
| Account paid order focus | No checkout/payment nav | Future actions should be receipt, tracking, archive, or resend, not checkout. |

If there is no active checkout/payment, the user should not be able to navigate
to an empty mysterious checkout tab. If an old deep link or restored state lands
on payment without an active attempt, show a quiet empty state:

```text
No active payment.
Finish a letter in Write to review and pay.
```

What replaces `c checkout` in Account:

- Dashboard: no replacement.
- Address book rows: `enter details`, `u use`, `e edit`.
- Recipient detail: `u use`, `e edit`, `esc recipients`.
- Unpaid order row/detail: `p continue payment`.
- Failed, expired, or canceled order row/detail: `p retry payment`.
- Paid order row/detail: no payment action. Show receipt/mail-state actions
  only when those product surfaces exist.

## Step Progression

Primary Write progression:

1. Welcome
2. Sender fields
3. Recipient fields
4. Letter body
5. Preview
6. Review
7. Payment
8. Confirmation/mail status

Primary next action:

- `enter` is the primary action for single-line fields, list items, review
  approval, and focused buttons/actions.
- `ctrl+n` is the explicit "next step" chord for multiline editors or places
  where `enter` inserts content.
- `tab` moves focus between fields or sections. It can move to the next field
  inside the same step, but it should not submit payment, confirm review, or
  perform a destructive action.
- `ctrl+s` means save. It may save/update a recipient, save a draft, or save a
  future setting. It must not mean generic progress, review, confirm, pay, or
  send.

Allowed key meanings by workflow:

| Context | `enter` | `tab` | `ctrl+n` | `ctrl+s` |
| --- | --- | --- | --- | --- |
| Welcome | Start Write | No-op or next focus if introduced | Start Write | No save action unless a draft exists. |
| Sender name/profile/email | Advance to next sender field or Recipient after final sender field | Move sender field focus | Move to next step | Save draft or sender profile only when the focused state supports it. |
| Recipient name/address | Advance field or continue to body | Move between manual recipient fields | Move to next step | Save/update recipient when complete and identified. |
| Saved-recipient picker | Use selected recipient | Move focus out of picker | Move to next step only after applying or leaving picker | No picker save action. |
| Letter body | Insert newline | Move focus/toolbar if present | Preview | Save draft. |
| Preview | Open Review when complete | Move preview controls if present | Open Review when complete | Save draft/artifact only, not review. |
| Review | Confirm and create/open payment | Move between review actions | Confirm only if explicitly shown | Save draft/artifact only, not payment. |
| Payment | Open/copy/refresh focused payment action | Move payment controls if present | No generic next | No save action unless saving receipt preferences exists. |
| Confirmation | Close or return to Account, depending focused action | Move available actions | No generic next | No save action. |

## Focus Model

The TUI has three focus classes:

- Field focus: a text input or textarea owns printable characters.
- Section focus: a panel/list/detail owns navigation keys and local actions.
- Action focus: a specific footer/button-like action is selected when a screen
  has multiple explicit actions.

Focus rules:

- On entering Write, focus starts on the first incomplete field.
- `write / sender` owns sender profile setup. If the saved return address is
  missing, unchecked, or stale, the return-address field appears in Sender so
  users can save/check it without leaving the draft. Account Settings remains
  the permanent management home.
- On entering Account, focus starts on the Account dashboard.
- `tab` and `shift+tab` move between fields or sibling sections.
- `left`/`right` may mirror `shift+tab`/`tab` for section movement on
  non-editing screens. Recipient compose is the exception where right enters
  the visible saved-recipient picker and left returns to the manual form.
- `up`/`down` move within a focused list or scroll a focused preview. They do
  not silently jump to another panel.
- Detail views are focused states. `enter` opens detail from a focused list;
  `esc` returns to that list.
- Selection must always stay visible through list windowing/pagination.

Saved-recipient focus:

- Recipient compose may show saved recipients, but the saved-recipient picker
  is not actionable until focus intentionally moves into it.
- The recipient name field starts with field focus. `enter` advances to the
  address field; it does not apply a saved recipient.
- `tab` and `shift+tab` stay within the manual recipient form. Right arrow
  enters the saved-recipient picker when contacts exist; left arrow or `esc`
  returns to the field that opened it.
- Moving focus into the saved-recipient picker should be visible in the
  breadcrumb, panel title, selection marker, and footer.
- While the picker has focus, `up`/`down` select recipients and `enter` uses
  the selected recipient.
- While editing an existing saved recipient, picker actions are disabled unless
  the user leaves edit focus and intentionally focuses the picker again.

## Footer And Action Bar Rules

Footer construction should come from the same keymap/action model used by
`Update`, not from unrelated string assembly.

Rules:

- Show only actions valid for the current focus.
- Put movement first, then primary action, then secondary actions, then exit.
- Bold the keystroke, keep the label plain.
- Do not show payment commands unless the focused object supports payment.
- Do not show save commands unless the current object can be saved.
- Do not combine unrelated surfaces. For example, Account address book focus
  should not show checkout/payment actions; payment focus should not show
  address-book edit actions.
- Prefer honest disabled/empty state copy in the body over disabled commands in
  the footer.
- Hard-global shortcuts can stay available without being repeated everywhere.
  Keep `q quit` visible on the welcome/start surface, but keep preview, review,
  payment, Account, and editing footers local to the focused object.

Recommended footer order:

```text
movement/context -> primary action -> secondary actions -> esc/back
```

Examples:

```text
tab sections | enter details | esc back
up/down recipients | enter details | u use | e edit | esc back
up/down orders | enter details | p retry payment | esc back
y copy | r refresh | R raw link | esc review
```

## Account Product Model

Account is the user's durable account surface, not order history with extras.
It owns:

- identity/session state;
- access state;
- saved recipients/address book;
- recent mail/orders;
- selected detail for the focused list item;
- future preferences/settings.

Account sections:

| Section | Purpose | Focus Behavior |
| --- | --- | --- |
| Dashboard | Identity, access/preference summary, counts, local-session copy | Opens first. `enter` does nothing unless a focused dashboard action exists. |
| Address book | Saved recipients, visible reuse/edit path | `up/down` select, `enter` opens recipient detail, `u` uses in Write, `e` edits in Write. |
| Recent mail | Orders/payment/mail status | `up/down` select, `enter` opens order detail, `p` only for relevant payment actions. |
| Selected detail | Focused order or recipient detail | Entered from a list. `esc` returns to parent list. |
| Access/preferences | Future account settings | Show unavailable only until app read models exist. Do not fake state in TUI. |

Account key meanings:

| Focus | `enter` | `u` | `e` | `p` | `esc` | Arrows | `tab` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Dashboard | Activate focused dashboard action, otherwise no-op | No-op | No-op | No-op | Return to previous surface | No list movement | Move to Recent Mail, then Address Book |
| Address book | Open recipient detail | Use recipient in Write | Edit recipient in Write | No-op | Return to previous surface | `up/down` select recipient | Move sections |
| Recipient detail | No-op unless detail actions are introduced | Use recipient in Write | Edit recipient in Write | No-op | Return to Address Book | Optional previous/next recipient | Return/move sections |
| Recent mail | Open order detail | No-op | No-op | Continue/retry payment only when relevant | Return to previous surface | `up/down` select order | Move sections |
| Order detail | No-op unless detail actions are introduced | No-op | No-op | Continue/retry payment only when relevant | Return to Recent Mail | Optional previous/next order | Return/move sections |

Local/unauthenticated sessions:

- Account still opens to Dashboard.
- Dashboard explains local compose mode and that SSH identity is required for
  saved recipients/history.
- Address book and recent mail show intentional empty states.
- No payment or save actions appear unless the local state actually supports
  them.

## Implementation Plan

1. Introduce an explicit keymap/action layer for `Update` and footer rendering.
   Each screen/focus state should declare actions once, then both input handling
   and footer copy consume that declaration.
2. Remove `c checkout` as a global shortcut and from Account footers. Rename
   user-facing checkout surfaces to `payment` where they are part of the
   send-mail flow.
3. Add an explicit saved-recipient picker focus in recipient compose. Saved
   recipients remain visible, but `enter` only applies one after the user moves
   focus into the picker.
4. Normalize Write progression: `enter` activates/advances, `ctrl+n` advances
   from multiline editors, and `ctrl+s` is save-only. Move current
   review/payment progression off `ctrl+s`.
5. Rebuild Account footer actions from focused section state so payment actions
   appear only on unpaid/retryable order focus and never on saved recipients,
   paid orders, or dashboard.
6. Add interaction tests for field-vs-global key precedence, saved-recipient
   picker focus, Account section actions, payment action visibility, and the
   absence of ambient checkout navigation.
