# Contributing

## Development setup

1. Install Go 1.27.1 and `just`.
2. Run `just gen` after changing types under `api/`.
3. Run `go test ./...` and `go vet ./...` before you open a pull request.

## Code changes

- Keep changes focused on one problem.
- Follow the existing package layout and Go style.
- Keep Kubernetes objects owned by their Application when deletion should clean them up.
- Do not add configuration for fixed cluster service addresses.

## Commits

Use a short imperative title. For a larger change, add a body that explains what changed and why.

Examples:

- `Add config validation`
- `Fix build job cancellation`
