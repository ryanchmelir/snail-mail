# Changelog

## 2026-05-29

### Added

- Added `docs/product-architecture-direction.md` with the product thesis,
  audience, UX principles, architecture direction, current gaps, and build
  slices.
- Added `docs/project-context.md` to capture current product decisions,
  principal defaults, deployment recommendation, data posture, and next slice.
- Added focused TUI interaction tests for key handling, status rendering, send
  transition behavior, and render purity.

### Changed

- Updated the README Go prerequisite to match `go.mod`.
- Linked the README to the production direction and context documents.
- Made TUI status text derived from the active step instead of mutating model
  state during render.

### Fixed

- Prevented `q` from quitting while a user is typing in a text input or
  textarea.
- Kept `q` as a quit shortcut on non-editing screens.
- Made Enter on the sent screen actually close the app.
- Removed the unused stored SSH session from the TUI model.

### Verified

- `go test ./...`
- `go vet ./...`
