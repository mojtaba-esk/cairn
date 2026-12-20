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
./bin/cairn demo
```

Default providers are `fake` so the quickstart works without API keys. Point `embed` and `chat` at Ollama or an OpenAI-compatible server for real models.

If `migrate up` reports an embedding dimension mismatch, the Compose volume still holds an index from another model. Run `./bin/cairn doctor`, then `./bin/cairn reindex`, then ingest again. `make demo` uses `eval/ci.yaml` and ignores a local `cairn.yaml`.
