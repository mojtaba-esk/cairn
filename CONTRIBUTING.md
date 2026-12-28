# Contributing

## First change in 15 minutes

1. Install Go 1.27+ and Docker.
2. `docker compose -f deploy/docker-compose.yml up -d postgres`
3. `make test`
4. Pick an item from [docs/good-first-issues.md](docs/good-first-issues.md).
5. Add a test with the change and run `make test` again.

## Setup

1. Install Go 1.27 or newer.
2. Install Docker for integration and E2E tests.
3. `make test` runs unit tests. `make ci` runs fmt, lint, unit coverage, integration, e2e, eval, and govulncheck. GitHub PR CI also scans secrets and the container image. Public docs are Markdown in `docs/`.

## Workflow

- Keep packages aligned with the layout in `docs/architecture.md`.
- Add tests with the change.
- Do not commit secrets.
- Use conventional commit prefixes: `feat:`, `fix:`, `test:`, `docs:`, `chore:`, `refactor:`.

## Branch protection recommendations

- Require the PR workflow to pass.
- Require linear history if the project later adopts it.
- Disallow force-push to `main`.

## Eval cases

Add golden cases under `eval/set.yaml`. Prefer questions an on-call engineer would actually ask. Include unanswerable cases.
