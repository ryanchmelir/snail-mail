# Changelog

## 2026-05-29

### Added

- Added `docs/product-architecture-direction.md` with the product thesis,
  audience, UX principles, architecture direction, current gaps, and build
  slices.
- Added `docs/project-context.md` to capture current product decisions,
  principal defaults, deployment recommendation, data posture, and next slice.
- Added `internal/domain` with postal address normalization, letter drafts, and
  validated lifecycle state transitions.
- Added user, SSH identity, draft, and mail event domain primitives.
- Added `internal/app` with a compose preview use case for turning raw TUI input
  into domain-backed preview data.
- Added `internal/storage` with a persistence boundary for users, SSH
  identities, drafts, letters, and mail events.
- Added `internal/storage/memory` as a local/test implementation of the storage
  boundary.
- Added domain and app unit tests.
- Added storage tests for identity lookup, identity revocation, draft updates,
  letter events, and cross-user overwrite protection.
- Added focused TUI interaction tests for key handling, status rendering, send
  transition behavior, and render purity.

### Changed

- Updated the README Go prerequisite to match `go.mod`.
- Linked the README to the production direction and context documents.
- Made TUI status text derived from the active step instead of mutating model
  state during render.
- Wired the TUI preview through the app layer instead of local ad hoc trimming
  and placeholder logic.

### Fixed

- Prevented `q` from quitting while a user is typing in a text input or
  textarea.
- Kept `q` as a quit shortcut on non-editing screens.
- Made Enter on the sent screen actually close the app.
- Removed the unused stored SSH session from the TUI model.
- Prevented the stub send action from advancing when required draft fields are
  missing.

### Verified

- `go test ./...`
- `go vet ./...`
