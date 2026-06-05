# CLI Directory Submission

Prepared: 2026-06-04

Use this as the paste-ready packet for CLI Directory after the launch gate in
[Launch Distribution Plan](launch-distribution-plan.md) clears.

Submission surface: https://www.cli.directory/

The current submission page builds a GitHub issue. It asks for a CLI name,
GitHub repo, repository/creator, install command, and use cases.

Status: hold until the form confirms a hosted closed-source SSH app can use a
website/docs link instead of a public source repo. Do not submit a decoy README
repo.

## Gate

Submit only after:

- Invite gate is off.
- Stripe is live.
- `ssh stamps.sh` is the public command.
- At least one live paid order has completed end to end.
- CLI Directory accepts hosted closed-source tools without a public source repo.

## Fields

CLI name:

```text
stamps.sh
```

GitHub repo:

```text
Do not submit unless CLI Directory accepts https://stamps.sh as the tool/docs link.
```

Repository / creator:

```text
Ryan Chmelir
```

Install command:

```sh
ssh stamps.sh
```

Short reason the tool matters:

```text
Hosted SSH app for sending real postal letters from the terminal: write, validate addresses, preview, pay, and mail without installing a local binary.
```

Use cases:

```text
stamps.sh is for people who live in terminals but still need to send something physical. Run ssh stamps.sh, compose a one-off letter in a keyboard-first TUI, confirm the mailing details, preview the exact PDF, pay through Stripe, and let the app handle printing, postage, and mailing. Useful for thank-you notes, personal letters, founder/customer follow-ups, and small moments where paper mail is warmer than another email.
```

## Notes For The GitHub Issue

CLI Directory appears optimized for installable binaries. `stamps.sh` should be
submitted honestly as a hosted SSH app:

- No local binary is required.
- The command is the entrypoint.
- The product is cross-platform anywhere OpenSSH and a normal terminal are
  available.
- The core product repository is not open source.

## Optional Media

If the generated issue or maintainer thread supports media, use the public demo:

```text
https://stamps.sh/brand/stamps-public-launch-demo.gif
https://stamps.sh/brand/stamps-public-launch-demo.mp4
https://stamps.sh/brand/stamps-public-launch-demo-light.gif
```

Do not attach screenshots or recordings that show invite usernames, checkout
tokens, real addresses, order IDs, raw payment links, or personal data.

## Pre-Submit Check

- Confirm the generated GitHub issue body uses `ssh stamps.sh` as the command.
- Confirm no invite username, payment token, order ID, or personal data appears
  in the generated issue URL.
- Confirm the submission does not imply the core product is open source.
