# trmn Submission

Prepared: 2026-06-04

Use this as the paste-ready packet for trmn after the launch gate in
[Launch Distribution Plan](launch-distribution-plan.md) clears.

Submission surface: https://trmn.sh/tools/submit

The current form asks for tool name, repository URL, description, category,
language, and why the tool is useful. The guidelines emphasize active
maintenance/stability, clear purpose, quality README documentation, CLI/TUI
focus, and open-source/public repo.

Status: hold. The core product repository is not planned to be open source, and
trmn appears to require an open-source/public source repo. Do not submit with a
docs-only repo unless trmn explicitly confirms closed-source hosted SSH services
are eligible.

## Gate

Submit only after:

- Invite gate is off.
- Stripe is live.
- `ssh stamps.sh` is the public command.
- At least one live paid order has completed end to end.
- trmn confirms closed-source hosted SSH services are eligible, or the policy
  changes.

## Fields

Tool name:

```text
stamps.sh
```

Repository URL:

```text
Do not submit unless trmn confirms a docs/website link is acceptable.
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

Also state clearly that the core service is closed source if asked.

## Optional Media

If trmn confirms closed-source hosted SSH apps are eligible and accepts a demo
asset, use:

```text
https://stamps.sh/brand/stamps-public-launch-demo.gif
https://stamps.sh/brand/stamps-public-launch-demo-light.gif
```

Do not use the asset to imply the core product repository is open source.

## Pre-Submit Check

- Confirm trmn has not already listed `stamps.sh`.
- Confirm the generated duplicate warning is clear or absent.
- Confirm trmn accepts closed-source hosted SSH apps.
- Confirm the submission does not imply the core product is open source.
- Confirm no invite username, payment token, order ID, or personal data appears
  in the submission.
