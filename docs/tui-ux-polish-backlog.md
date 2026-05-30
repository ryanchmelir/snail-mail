# TUI UX Polish Backlog

This note captures deferred product/UX critique that should not interrupt the
current TUI workstream, but also should not be lost. Treat this as the next
larger TUI polish direction after the current navigation-contract slices land.

## Product Principle

The TUI should feel like a polished customer product, not an exposed app
implementation. The terminal can be technical and delightful, but customer
surfaces should hide internal IDs, noisy global controls, and partial concepts
that do not yet have an understandable workflow.

## Footer Scope

The bottom footer should be local to the current focus.

Do not use it as a dump of global app controls that are already obvious from
top-level navigation. For example, Account recent-mail focus should not need to
show `w write` in the footer when Write is a persistent top-level destination.

Preferred rule:

- Footer shows what can be done with the current focused object.
- Top nav shows app-level destinations.
- Hard-global escape/quit behavior can exist without being repeated everywhere.

Current status:

- Account footers no longer repeat `w write` or `q quit`; those keys still work
  as hidden app-level shortcuts.
- Preview, review, and payment footers no longer repeat `q quit`; the shortcut
  still works as hidden global behavior on non-editing screens.
- Write footers now advertise one forward path: `tab` for field/step
  progression, `esc` for back, `enter` for activation or multiline newlines,
  and `ctrl+s` for save-only actions.
- Broader footer cleanup remains for other surfaces where local actions still
  feel dense or mixed.

## Account Navigation Model

Status: initial implementation landed. Account now uses one active focus at a
time with an Account menu and one content section.

Implemented direction:

```text
account
> overview
  address book
  recent mail
  access
  settings
```

Then the right/content panel changes based on menu selection.

Suggested behavior:

- Up/down moves the left menu.
- Right or enter enters address book or recent mail.
- Left or escape returns from address book, recent mail, or detail views to the
  previous Account focus.
- Only one thing on the screen should look actively focused.
- Inactive sections may remember selection, but their remembered row should be
  visually subdued and should not show the same strong `>` cursor as the active
  focus.

Remaining follow-up:

- Internal IDs and draft/autosave copy still need a customer-facing pass.
- Contact delete/merge still needs app/storage contracts before TUI controls can
  become real.

## Saved Recipient Picker

Implemented direction:

- `tab` and `shift+tab` stay within the manual recipient fields.
- Right arrow intentionally enters the saved-recipient picker when contacts
  exist.
- Left arrow, `esc`, or `shift+tab` returns from the picker to the field that
  opened it.
- The picker shows no active row or `enter` action until it has explicit focus.
- The focused picker says `enter use recipient`, not `enter apply`.

Watch in manual QA:

- Arrow-key entry into the picker should feel intentional and should not make
  ordinary text editing feel brittle.

## Internal IDs And Dev Strings

Status: initial customer-copy pass landed for normal TUI surfaces.

Customer-facing TUI surfaces should not expose long internal IDs, raw provider
IDs, artifact IDs, payment row IDs, user IDs, or implementation-shaped status
strings unless the user explicitly opens a support/debug view.

Preferred customer identifiers should be short and product-shaped, for example:

```text
mail_9K2M
paid
queued for mailing
```

Admin/support tooling can expose precise internal IDs.

Implemented so far:

- Normal Account, preview/review, payment, and recent-mail surfaces use short
  `mail_...` references instead of raw user, draft, payment, or artifact IDs.
- Preview no longer labels customer-facing metadata as `Artifact`, `Bytes`, or
  `Hash`.
- Payment fallback copy says backup payment link instead of raw provider
  fallback, while keeping exact provider URLs hidden behind an explicit action.
- Address review copy says address check/use address instead of
  validation/approval.
- Sender profile copy now distinguishes the persistent profile receipt from
  one-off draft receipt email, and Account Settings actions say
  `save profile` / `check address`.
- Exact support/debug ID reveal remains future work.

## Draft And Autosave UX

Status: quieted until there is a real resume/discard workflow.

The product mentions draft/autosave, but the user value is not yet obvious.

Either make it a coherent workflow:

- show `draft saved 12:41 AM`;
- offer `resume last draft`;
- offer `discard draft`;
- explain recovery only when relevant;

or keep autosave quiet until the feature has visible recovery and discard
behavior.

Implemented so far:

- Normal Account/welcome/session surfaces no longer show `draft id` or
  `autosave` rows.
- Write welcome describes the current `letter` as empty, in progress, or ready
  for review instead of calling it a draft.
- While editing, the footer can say `saved`; it does not expose the durable
  draft ID.

## Proposed Future Slice

TUI/UX Account And Focus Model Polish:

- Redesign Account around one active focus model.
- Continue removing global/top-nav clutter from local footers beyond the first
  Account footer pass.
- Ensure only one active selection indicator is visually dominant.
- Propose recipient picker key behavior before implementation.
- Continue hiding internal IDs unless an explicit support/debug view is added.
- Add real draft resume/discard/recovery before making draft persistence
  prominent.

The app-level address validation/correction contract is now stable enough for
the recipient preview flow. Future address UX polish should keep using that app
read model and still avoid provider or storage knowledge in the TUI. Approved
normalized corrections should become the canonical draft address before payment
preview; do not treat correction approval as display-only confirmation.
