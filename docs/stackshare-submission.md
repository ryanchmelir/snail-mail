# StackShare Submission

Prepared: 2026-06-04

Use this as the paste-ready packet for StackShare after the launch gate in
[Launch Distribution Plan](launch-distribution-plan.md) clears.

Submission surface: StackShare "List a New Tool" modal.

The current modal asks for a square icon, tool name, website URL, secondary URL,
tagline, description, and semicolon-separated features.

## Gate

Submit only after:

- Invite gate is off.
- Stripe is live.
- `ssh stamps.sh` is the public command.
- At least one live paid order has completed end to end.

## Fields

Square icon:

```text
internal/web/assets/icon-512.png
```

Tool name:

```text
stamps.sh
```

Website URL:

```text
https://stamps.sh/
```

Secondary URL:

```text
https://stamps.sh/
```

Tagline:

```text
Real mail, sent like code.
```

Description:

```text
An SSH app for sending real physical letters from your terminal. Write a one-off letter, confirm sender and recipient addresses, preview the exact PDF, pay through Stripe, and let stamps.sh handle printing, postage, and mailing.
```

Features:

```text
Hosted SSH app; keyboard-first TUI; real postal letters; address validation; saved recipients; exact PDF preview; Stripe Checkout; printing and mailing handled
```

## Similar-Tool Warning

The StackShare modal may show unrelated "similar tools" based on the word
`stamps`. That is expected. `stamps.sh` is distinct because it is a hosted SSH
mail app, not a versioning, watermarking, DNS, or recognition tool.

## Pre-Submit Check

- Confirm StackShare has not already listed `stamps.sh`.
- Confirm the icon preview uses the current stamp mark.
- Confirm no invite username, payment token, order ID, or personal data appears
  in the form.
