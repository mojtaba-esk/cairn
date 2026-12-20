# Contributing

## Setup

1. Install Go 1.27 or newer.
2. Install Docker for integration and E2E tests.
3. `make test` runs unit tests. `make ci` runs the PR suite.

## Workflow

- Keep packages aligned with the layout in `docs/PLAN.md` and `docs/architecture.md`.
- Add tests with the change.
- Do not commit secrets.
- Use conventional commit prefixes: `feat:`, `fix:`, `test:`, `docs:`, `chore:`, `refactor:`.

## Branch protection recommendations

- Require the PR workflow to pass.
- Require linear history if the project later adopts it.
- Disallow force-push to `main`.

## Eval cases

Add golden cases under `eval/set.yaml`. Prefer questions an on-call engineer would actually ask. Include unanswerable cases.
