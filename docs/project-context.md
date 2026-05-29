# Snail Mail Project Context

This document stores the current product decisions and operating assumptions so
future work can resume without reconstructing the whole conversation.

## Current Product Shape

- Working concept: an SSH TUI for sending real personal letters through
  USPS-compatible fulfillment.
- Working positioning: "Real mail, sent like code."
- Product/domain naming: `stamps.sh` is available and plausible, but not final.
- Initial audience: developers attracted by novelty, taste, and terminal-native
  workflows; personal mail is the first real use case.
- Launch style: invite-only.
- Signature launch loop: invites are delivered by mail, initiated from the
  terminal.
- Payment default: Stripe.
- Mail provider default: Lob, unless evaluation reveals a better fit.

## Principal Defaults

- Keep Go, Wish, Bubble Tea, and Lip Gloss for the flagship SSH experience.
- Build a modular monolith first: one codebase, clear internal boundaries,
  multiple entrypoints as needed.
- Keep business truth outside the TUI. The TUI should call application services;
  payment, rendering, fulfillment, persistence, and lifecycle state should live
  behind tested domain boundaries.
- Use fake providers before real providers so Stripe and Lob integrations can be
  tested without moving money or mail.
- Treat privacy as table stakes, not the lead marketing angle. The product can
  feel cool and personal while still redacting logs, encrypting sensitive data,
  and giving users clear archive/delete controls.

## Deployment Recommendation

Default to Fly.io for the first production architecture unless a later
constraint changes the decision.

Why:

- SSH/TCP services fit Fly better than platforms focused only on HTTP apps.
- Go binaries, workers, and webhook/API processes can deploy cleanly.
- Private networking is useful once the SSH app, worker, API, Postgres, and
  Redis/queue live as separate processes.
- It supports small, invite-only beta economics without overbuilding.

Likely early topology:

- `snailmail-sshd`: public SSH endpoint.
- `snailmail-api`: HTTPS endpoint for payment and fulfillment webhooks.
- `snailmail-worker`: rendering, payment reconciliation, fulfillment jobs.
- Postgres: primary durable store.
- Redis or Postgres-backed queue: choose when the job semantics are clearer.
- Object storage: encrypted rendered artifacts and previews.

Re-evaluate before public launch if operational needs, compliance needs, or unit
economics point elsewhere.

## Data Posture

Privacy is not expected to be the main sales angle, but the system still handles
private words, physical addresses, and payments.

Recommended default:

- Drafts are persisted so disconnects are survivable.
- Sent letters keep immutable metadata, lifecycle events, and the approved
  artifact while the user wants an archive.
- Users can delete archived content.
- Logs never contain full addresses or letter bodies.
- Payment data stays with Stripe.
- Future retention controls can be a user setting, not a launch blocker.

## Current Slice

Slice 0 is prototype stabilization:

- Fix obvious TUI behavior bugs.
- Add focused interaction tests.
- Keep documentation current.

Next slice is a small domain core:

- Introduce letter, address, and lifecycle state types.
- Add state transition validation.
- Move preview/review data toward application services instead of keeping all
  truth inside the Bubble Tea model.

