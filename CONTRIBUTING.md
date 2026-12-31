# Contributing

Thank you for your interest in Kalp. Contributions use issues and pull requests on GitHub.

## Before you start

1. Open an issue or find an existing issue that describes the work.
2. Comment on the issue so a maintainer can assign it to you.
3. Choose an issue from the current milestone when possible. See the GitHub milestones.
4. Ask about the design in the issue before you write a large change.

## Development setup

Install Go 1.27.1 and `just`. Build the controller and run the checks:

```sh
go build ./...
go test ./...
go vet ./...
```

After you change types under `api/`, regenerate the CRDs and deepcopy code:

```sh
just gen
```

For website changes, run the website checks:

```sh
cd website
npm ci
npm run check
npm run build
```

## Pull requests

Use this workflow for every change:

1. Fork the repository.
2. Create a short branch from `main`.
3. Keep the change focused on one issue.
4. Do not reformat unrelated files.
5. Run `go build ./...`, `go test ./...`, and `go vet ./...`.
6. Update the documentation when behavior changes.
7. Open a pull request and link the issue with `Closes #<issue>`.

The `main` branch is protected. A maintainer reviews and merges every pull request. Use squash merge.

Keep pull requests small. Rebase on `main` when the branch becomes stale. Split a large feature into smaller pull requests when possible.

## Commits

Use a short imperative title. Add a body when the change needs an explanation.

Examples:

- `Add ApplicationKey controller`
- `Fix build job cancellation`

## Issues

Include these details in a bug report:

- Commit or version.
- Kubernetes version.
- Resource or manifest that you used.
- Expected result.
- Actual result.
- Sanitized controller logs or events.

Do not include tokens, kubeconfig files, decrypted secrets, or private keys in an issue.

For a security problem, do not open a public issue. Contact the maintainer privately.

## Code guidelines

- Follow the existing package layout and Go style.
- Keep changes small and limited to the requested task.
- Do not add dependencies unless the task needs them.
- Keep Kubernetes objects owned by their Application when deletion must clean them up.
- Do not add configuration for fixed cluster service addresses.
- Do not commit decrypted secrets, bearer tokens, or kubeconfig files.
- Grant the least RBAC that a workflow needs.
- Keep the controller API Kubernetes-native. Do not add a separate HTTP API server.

## Milestones and labels

Maintainers use labels to organize work:

- `area/controller`
- `area/applicationkey`
- `area/build`
- `area/website`
- `area/dev-env`
- `good first issue`
- `help wanted`
- `needs-triage`

Issues for the current release belong to a GitHub milestone. A maintainer reviews the milestone and labels every week.
