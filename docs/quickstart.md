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

3. Ingest and ask. One-shot CLI commands are the default:

```bash
./bin/cairn ingest examples/runbooks
./bin/cairn ask "How do I fail over the payments database?"
```

Optional interactive surfaces:

```bash
./bin/cairn console
./bin/cairn web
```

`cairn console` keeps a prompt for questions, `:ingest`, `:search`, and `:sources`. Follow-up questions keep that session; `:new` starts a fresh chat. `cairn web` serves a chat page at `http://127.0.0.1:8080/ui`. Press Enter to ask. Up arrow recalls the latest prompt. Follow-ups keep the current chat. New chat starts over. Stop or Escape cancels a request. Screenshots of that page are in the [README](../README.md#web-chat). `cairn serve` stays API-only unless you pass `--ui` or set `server.ui_enabled`. A step-by-step `celestia-app` console example is in [console.md](console.md).

4. Run the demo:

```bash
make demo
```

Default providers are `fake` so the quickstart works without API keys. Point `embed` and `chat` at Ollama, OpenAI, Anthropic, or OpenCode. See the configure section in the [README](../README.md).

The CLI default config path is `cairn.yaml`. If that gitignored file exists, `./bin/cairn demo` uses it. `make demo` passes `--config eval/ci.yaml` and uses the isolated `cairn_ci` database.

If `migrate up` reports an embedding dimension mismatch, the Compose volume still holds an index from another model. Run `./bin/cairn doctor`, then `./bin/cairn reindex`, then ingest again. `cairn init` writes a starter config.
