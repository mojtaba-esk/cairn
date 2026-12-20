# Cairn starter

This directory is a tiny in-repo starter: sample docs, a golden set, and a workflow that runs the eval gate.

A separate public `cairn-starter` repository was not created.

## Layout

- `docs/` — two short runbooks
- `eval/set.yaml` — golden questions, including one unanswerable case
- `eval/cairn.eval.yaml` — gate thresholds
- `.github/workflows/eval.yml` — copy-paste CI

## Local run

From the Cairn repository root, with Postgres on 5433:

```bash
export CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn_ci?sslmode=disable
go run ./cmd/cairn --config eval/ci.yaml migrate up
go run ./cmd/cairn --config eval/ci.yaml ingest examples/starter/docs
go run ./cmd/cairn --config eval/ci.yaml ask "How do I restart the billing worker?"
go run ./cmd/cairn --config eval/ci.yaml eval run -f examples/starter/eval/set.yaml --mode live -o /tmp/starter.json
go run ./cmd/cairn --config eval/ci.yaml eval gate /tmp/starter.json --config examples/starter/eval/cairn.eval.yaml
```
