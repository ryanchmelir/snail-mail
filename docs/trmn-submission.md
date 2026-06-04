# trmn Submission

Prepared: 2026-06-04

Use this as the paste-ready packet for trmn after the launch gate in
[Launch Distribution Plan](launch-distribution-plan.md) clears.

Submission surface: https://trmn.sh/tools/submit

The current form asks for tool name, repository URL, description, category,
language, and why the tool is useful. The guidelines emphasize active
maintenance/stability, clear purpose, quality README documentation, CLI/TUI
focus, and open-source/public repo.

## Gate

Submit only after:

- Invite gate is off.
- Stripe is live.
- `ssh stamps.sh` is the public command.
- At least one live paid order has completed end to end.
- The repository is public and intentionally shareable.
- README/docs are acceptable as the public documentation surface.

## Fields

Tool name:

```text
stamps.sh
```

Repository URL:

```text
https://github.com/ryanchmelir/snail-mail
```

Description:

```text
stamps.sh is a hosted SSH TUI for sending real postal letters from a terminal. Connect with ssh stamps.sh, write a one-off letter, validate sender and recipient addresses, preview the exact PDF, pay through Stripe, and let the service handle printing, postage, and mailing.
```

Category:

```text
TUI
```

Fallback category if `TUI` is unavailable:

```text
CLI
```

Language:

```text
Go
```

Why is this tool useful?

```text
It turns a physical letter into a simple terminal workflow: no local binary, no traditional web account, and no copy-pasting into a print/mail service. It is useful for developers and terminal-heavy people who want to send personal thank-you notes, customer follow-ups, family letters, or other one-off paper mail without leaving their normal environment.
```

## Reviewer Notes

trmn explicitly welcomes self-promotion, but asks for honesty. If the form or
reviewer needs context, use:

```text
stamps.sh is hosted over SSH rather than distributed as a local binary. The install/use command is ssh stamps.sh.
```

## Pre-Submit Check

- Confirm trmn has not already listed `stamps.sh`.
- Confirm the generated duplicate warning is clear or absent.
- Confirm the repository is public or intentionally shareable.
- Confirm README/docs explain how to run `ssh stamps.sh`.
- Confirm no invite username, payment token, order ID, or personal data appears
  in the submission.
