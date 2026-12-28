# Deployment

## Compose

`docker compose -f deploy/docker-compose.yml up --build` starts Postgres, Ollama, and Cairn. Compose mounts the host Ollama models directory and does not pull models. The default store is `/usr/share/ollama/.ollama/models`; override it with `CAIRN_OLLAMA_MODELS`. The demo embedder is `qwen3-embedding:0.6b` and the demo chat model is `qwen3.5:9b`. Compose is a local demo: it binds `:8080`, serves the web UI at `http://127.0.0.1:8080/ui`, and leaves auth off. HTTP ingest inside the container is limited to `/examples`.

Compose creates a separate `cairn_demo` database for the Cairn container. Host CLI commands keep using `cairn` on port 5433. `cairn serve` applies migrations on start. After the stack is up, ingest `/examples/runbooks` from the UI or with `POST /v1/sources`.

## Helm

```bash
helm template cairn deploy/helm/cairn
helm upgrade --install cairn deploy/helm/cairn
```

The chart can run an in-cluster pgvector Postgres or point `database.url` at an external database.

## Bare metal

Run `cairn migrate up` then `cairn serve` with `cairn.yaml` and env secrets.
