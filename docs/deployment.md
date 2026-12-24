# Deployment

## Compose

`docker compose -f deploy/docker-compose.yml up --build` starts Postgres and Cairn. Add `--profile ollama` for a local Ollama container. Compose is a local demo: it binds `:8080`, uses fake providers, and leaves auth off. HTTP ingest inside the container is limited to `/examples`.

`cairn serve` applies migrations on start. A leftover volume with a different embedding dimension fails readiness; run `cairn doctor` and follow [install](install.md).

## Helm

```bash
helm template cairn deploy/helm/cairn
helm upgrade --install cairn deploy/helm/cairn
```

The chart can run an in-cluster pgvector Postgres or point `database.url` at an external database.

## Bare metal

Run `cairn migrate up` then `cairn serve` with `cairn.yaml` and env secrets.
