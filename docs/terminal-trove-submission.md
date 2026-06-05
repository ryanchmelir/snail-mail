# Terminal Trove Submission

Prepared: 2026-06-04

Use this as the paste-ready Terminal Trove submission packet for `stamps.sh`.
Submit only after the gate in [Launch Distribution Plan](launch-distribution-plan.md)
clears.

## Basic Info

Name:

```text
stamps.sh
```

URL:

```text
stamps.sh
```

Tagline:

```text
Send real postal letters from SSH.
```

## Description

Describe your tool:

```text
stamps.sh is an SSH-native TUI for sending real postal letters without leaving the terminal. Connect with ssh, write a letter, manage sender and recipient addresses, preview the exact PDF, pay through Stripe, and let the app handle printing and mailing.
```

Standout features:

```text
Features include structured address validation, saved recipients and sender profiles, exact PDF previews, Stripe Checkout handoff, mail status history, and a keyboard-first writing flow that feels at home in a terminal.
```

Other notable features:

```text
The app runs as a hosted SSH experience, so there is no local binary to install. It supports reusable profiles, contact email prefill, first-party payment links, and carrier-page PDFs designed for reliable fulfillment.
```

Who this is for / when to use it:

```text
For people who live in terminals but still need to send something physical: developers, founders, operators, support teams, and anyone who wants personal mail without opening a traditional web app.
```

## Technical Details

Primary language:

```text
go
```

License:

```text
proprietary
```

Operating systems:

```text
macos
linux
windows
```

Categories:

```text
ssh
tui
cli
cross-platform
productivity
```

## Install Instructions

Use one row per platform if Terminal Trove asks for platform-specific commands.

macOS:

```sh
ssh stamps.sh
```

Linux:

```sh
ssh stamps.sh
```

Windows:

```powershell
ssh stamps.sh
```

Package/manager label, if needed:

```text
OpenSSH / built-in SSH client
```

## Preview Assets

Terminal Trove requires a public PNG preview URL and recommends a GIF.

Recommended URLs once assets are hosted:

```text
https://stamps.sh/brand/terminal-trove-preview.png
https://stamps.sh/brand/stamps-public-launch-demo.gif
https://stamps.sh/brand/stamps-public-launch-demo-light.gif
```

Preview direction:

- PNG: clean terminal screenshot of the Write or Review screen.
- GIF: 8-12 second loop showing connect, write, review, and payment handoff.
- Do not include invite tokens, real addresses, checkout tokens, raw order IDs, or personal email addresses.
- Reproducible source: `internal/web/assets/stamps-public-launch-demo.tape`.
- Light source: `internal/web/assets/stamps-public-launch-demo-light.tape`.

## Pre-Submit Check

- Search Terminal Trove for `stamps.sh` one final time before submission.
- Confirm the public SSH command is `ssh stamps.sh`.
- Confirm the preview PNG URL returns a public `image/png`.
- Confirm the preview GIF URL returns a public `image/gif` if used.
- Confirm the GIF is the current VHS-generated launch demo, not an old static
  preview loop.
