# snail-mail

An SSH-only terminal UI that turns keystrokes into **real USPS mail**.

## What exists today

- SSH server powered by `charmbracelet/wish`
- Bubble Tea TUI that lets you compose a letter and preview it
- Initial domain/app layers for draft preview data and letter lifecycle state
- Storage interfaces plus an in-memory implementation for identity, drafts,
  letters, and events
- “Send” is currently **stubbed** (no Stripe + no mail API yet)

## Run locally

Prereqs:

- Go 1.23+

Then:

```bash
go mod download
go run .
```

In another terminal:

```bash
ssh -p 23234 localhost
```

### Config

Optional environment variables:

- `SNAILMAIL_HOST` (default `0.0.0.0`)
- `SNAILMAIL_PORT` (default `23234`)

The server stores an SSH host key at `.ssh/snailmail_ed25519` (created by Wish on first run).

## Next slices (suggested)

- Stripe Checkout / Payment Intent for “pay to send”
- Address entry as multi-line + basic validation
- Integrate a mail provider (Lob or PostGrid)
- Persist “drafts” and “sent” records
- Auth model (anonymous vs account vs SSH key identity)

## Product and architecture direction

See [`docs/product-architecture-direction.md`](docs/product-architecture-direction.md)
for the production thesis, UX principles, current prototype assessment, and
recommended architecture path.

See [`docs/project-context.md`](docs/project-context.md) for current product
decisions, principal defaults, deployment direction, and next-slice context.

See [`CHANGELOG.md`](CHANGELOG.md) for brief change history.
