# Quickstart

1. Start Postgres with pgvector:

```bash
docker compose -f deploy/docker-compose.yml up -d postgres
```

2. Build and migrate:

```bash
make build
export CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
./bin/cairn migrate up
```

3. Ingest and ask:

```bash
./bin/cairn ingest examples/runbooks
./bin/cairn ask "How do I fail over the payments database?"
```

4. Run the demo:

```bash
make demo
```

Default providers are `fake` so the quickstart works without API keys. Point `embed` and `chat` at Ollama or an OpenAI-compatible server for real models.

The CLI default config path is `cairn.yaml`. If that gitignored file exists, `./bin/cairn demo` uses it. `make demo` passes `--config eval/ci.yaml` and uses the isolated `cairn_ci` database.

If `migrate up` reports an embedding dimension mismatch, the Compose volume still holds an index from another model. Run `./bin/cairn doctor`, then `./bin/cairn reindex`, then ingest again. `cairn init` writes a starter config.
