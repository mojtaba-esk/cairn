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

Optional:

```bash
./bin/cairn console
./bin/cairn web
```

The console and web walkthrough is in [console.md](console.md). Screenshots are in the [README](../README.md#ask-from-the-console-or-browser).

4. Run the demo:

```bash
make demo
```

Default providers are `fake`, so the quickstart works without API keys. To use Ollama, OpenAI, Anthropic, or OpenCode, see [configuration.md](configuration.md) and the configure section in the [README](../README.md).

If `migrate up` reports an embedding dimension mismatch, run `./bin/cairn doctor`, then `./bin/cairn reindex`, then ingest again.
