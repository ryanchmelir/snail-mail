# snail-mail

An SSH-only terminal UI that turns keystrokes into **real USPS mail**.

## What exists today

- SSH server powered by `charmbracelet/wish`
- Bubble Tea TUI that lets you compose a letter and preview it
- Initial domain/app layers for draft preview data and letter lifecycle state
- Storage interfaces plus an in-memory implementation for identity, drafts,
  letters, and events
- Initial Postgres schema and storage adapter for durable persistence
- SSH public-key fingerprint identity with local in-memory auto-enrollment and
  draft autosave
- Initial deterministic PDF render artifact with page count, word count, byte
  count, content hash, and terminal preview
- Immutable rendered artifact storage in memory and Postgres
- Price quote and durable fake payment-intent review flow with idempotency and
  webhook-style status ingestion
- Final mail submission is currently **stubbed** (no real Stripe + no mail API
  yet)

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

To preview the current rendering and payment-review work, compose a longer
letter and advance to the preview screen. The preview shows PDF artifact
metadata, generated page text, and a price quote; use left/right arrows to move
between pages, then `ctrl+s` to review and `ctrl+s` again to create a fake
payment intent. When connected with an SSH key, the fake payment intent is
persisted with the saved letter and rendered artifact.

The local server accepts any SSH public key and uses its SHA256 fingerprint as a
temporary account identity. If your SSH client has no key to offer, create one
with `ssh-keygen -t ed25519`.

For invite-gated local access:

```bash
SNAILMAIL_REQUIRE_INVITE=true SNAILMAIL_INVITE_CODES=abc123 go run .
ssh -p 23234 invite-abc123@localhost
```

### Config

Optional environment variables:

- `SNAILMAIL_HOST` (default `0.0.0.0`)
- `SNAILMAIL_PORT` (default `23234`)
- `SNAILMAIL_STORAGE` (`memory` or `postgres`; defaults to `postgres` when a
  database URL is present, otherwise `memory`)
- `SNAILMAIL_DATABASE_URL` or `DATABASE_URL` for Postgres
- `SNAILMAIL_RUN_MIGRATIONS` (default `true` for Postgres)
- `SNAILMAIL_MIGRATIONS_DIR` (default `migrations`)
- `SNAILMAIL_REQUIRE_INVITE` (default `false`)
- `SNAILMAIL_INVITE_CODES` (comma-separated one-time invite codes bootstrapped
  into storage)

The server stores an SSH host key at `.ssh/snailmail_ed25519` (created by Wish on first run).

## Next slices (suggested)

- Real Stripe payment-intent creation behind the existing provider boundary
- Address validation and correction UX
- Idempotent final send submission
- Integrate a mail provider, likely Lob first
- Invite creation and mailed invite fulfillment

## Product and architecture direction

See [`docs/product-architecture-direction.md`](docs/product-architecture-direction.md)
for the production thesis, UX principles, current prototype assessment, and
recommended architecture path.

See [`docs/project-context.md`](docs/project-context.md) for current product
decisions, principal defaults, deployment direction, and next-slice context.

See [`docs/postgres-smoke-test.md`](docs/postgres-smoke-test.md) for running the
durable storage path locally.

See [`CHANGELOG.md`](CHANGELOG.md) for brief change history.
