# ToolShelf Submission

Prepared: 2026-06-04

Use this as the paste-ready packet for ToolShelf after the launch gate in
[Launch Distribution Plan](launch-distribution-plan.md) clears.

Submission surface: https://toolshelf.dev/

The current submission page asks for tool name, website URL, optional GitHub
URL, category, submitter name/email, and notes.

## Gate

Submit only after:

- Invite gate is off.
- Stripe is live.
- `ssh stamps.sh` is the public command.
- At least one live paid order has completed end to end.
- The GitHub repo link is acceptable to expose if included.

## Fields

Tool Name:

```text
stamps.sh
```

Website URL:

```text
https://stamps.sh
```

GitHub URL:

```text
https://github.com/ryanchmelir/snail-mail
```

Category:

```text
CLI Tools & Terminal
```

Your Name or Email:

```text
Ryan Chmelir
```

Notes:

```text
stamps.sh is a hosted SSH app for sending real postal letters from the terminal. It gives developers a keyboard-first TUI for writing a one-off letter, validating sender and recipient addresses, previewing the exact PDF, paying through Stripe, and letting the service handle printing, postage, and mailing. No local binary is required: the command is the product.
```

## Alternate Category

If `CLI Tools & Terminal` is unavailable when submitting, use:

```text
Developer Productivity
```

## Pre-Submit Check

- Confirm ToolShelf has not already listed `stamps.sh`.
- Confirm `https://stamps.sh` shows `ssh stamps.sh`.
- Confirm no invite username, payment token, order ID, or personal data appears
  in the notes.
- Confirm the GitHub repo link is public or intentionally shareable.
