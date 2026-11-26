# Repository Guidelines

## Project Structure

This repository is currently a minimal Bakkah project scaffold. The root contains `README.md`, `License`, `.gitignore`, and `.go-version` (Go 1.27.4). No application source, Go module, tests, or assets exist yet. Keep future Go code and its tests together in clear, focused packages; place static assets in a dedicated directory only when the application needs them. Keep repository-level documentation and configuration at the root.

## Build, Test, and Development

There is no buildable Go module or runnable application yet, so `go build`, `go test ./...`, and `go run .` are not currently applicable. When adding Go code, initialize and maintain `go.mod`, then use:

- `gofmt -w <paths>` to format changed Go files.
- `go test ./...` to run all package tests.
- `go build ./...` to compile all packages.

Document any new setup steps or required services in `README.md` alongside the code that introduces them.

## Coding Style and Naming

Follow standard Go conventions: tabs and `gofmt` formatting, mixed-case exported identifiers, and concise package names. Use lowercase, underscore-free Go filenames (for example, `server_test.go`). Keep packages focused and avoid introducing dependencies without a clear need. Match existing configuration and documentation style when extending the scaffold.

## Testing

Use Go's standard `testing` package unless the project adopts another framework. Name test files `*_test.go` and test functions `TestThing`. Add tests for new behavior and bug fixes; run `go test ./...` before submitting once a Go module exists. No coverage threshold is configured.

## Commits and Pull Requests

Existing history uses Conventional Commit subjects, such as `feat: ...`. Continue with a short type-prefixed subject (`feat:`, `fix:`, `docs:`, or `chore:`). Pull requests should explain the change and motivation, list validation performed, and link related issues when available. Include screenshots only for changes that add or alter a visual interface.

## Configuration and Security

Keep secrets and machine-specific settings out of version control. Update `.gitignore` when adding generated or local-only files. Preserve the license and avoid committing build artifacts.

## Permissions

Global rule:

- Ask the user first before making any code change.
- Show the intended change for review when possible.
- Wait for the user to accept or reject the change before editing project code, never change code else take premition from me.
- Always keep the changes in the code to be as simple as possible, straight to the point, with no comments added

### Allow

- Read tracked project files needed for the task.
- Read source code under `src/`, configuration under `config/`, and docs such as `README.md`, `CLAUDE.md`, and this file.
- Create new source or documentation files when they are required for the requested change.
- Edit application code, route files, models, security, utilities, tests, and markdown documentation.
- Update `package.json` when the task explicitly requires script or dependency changes.
- Run safe repo-local commands such as `rg`, `ls`, `sed`, `git status`, `pnpm lint`, and `pnpm test`.

### Deny

- Do not read, print, or copy secrets from `.env`, `.env.dev`, or any credential file.
- Do not modify `.env`, `.env.dev`, or other secret-bearing files unless the user explicitly asks.
- Do not modify `node_modules/`, generated caches, or log files.
- Do not change `pnpm-lock.yaml` unless dependency work is part of the task.
- Do not delete files, rename major directories, or rewrite large parts of the codebase without explicit approval.
- Do not run destructive git or shell commands such as `git reset --hard`, `git checkout --`, or broad `rm` operations.
- Do not alter deployment/infrastructure files (`Dockerfile`, `docker-compose.yml`, `ecosystem.config.cjs`) unless the task explicitly requires it.

## Token Efficiency
- Read only files relevant to the current task.
- Avoid scanning the entire repository unless necessary.
- Avoid repeating information already established.
- Keep responses concise.
- Do not generate documentation unless requested.
- Do not perform unnecessary tool calls.
- Summarize important context when starting a new task.
