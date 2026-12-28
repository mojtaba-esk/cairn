# Install

Cairn builds as one Go binary. There is no tagged GitHub Release, GHCR image, Homebrew tap, or published Helm repository yet.

## From a checkout

```bash
git clone https://github.com/mojtaba-esk/cairn.git
cd cairn
go install ./cmd/cairn
cairn version
```

Or:

```bash
make build
./bin/cairn version
```

## Container image

```bash
docker build -t cairn:dev -f deploy/Dockerfile .
docker run --rm -e CAIRN_DATABASE_URL=... -e CAIRN_SERVER_ADDR=:8080 -p 8080:8080 cairn:dev serve
```

## Docker Compose

```bash
docker compose -f deploy/docker-compose.yml up --build
```

`cairn serve` applies migrations on start. Compose starts Ollama against the host model store, serves the web UI at `/ui` on host port 8080, and stores the demo index in `cairn_demo`. The default models are `qwen3-embedding:0.6b` and `qwen3.5:9b`. Host CLI sessions keep using `cairn` on port 5433. A leftover host index with a different embedding dimension needs `cairn doctor`, `cairn reindex`, and a fresh ingest. See [troubleshooting](troubleshooting.md).

## Helm

```bash
helm template cairn deploy/helm/cairn
```

`helm upgrade --install` needs a cluster and a reachable image.

## After the first release

Tagged archives will be built by GoReleaser for linux/darwin amd64/arm64. Until a release exists, use a checkout or a locally built image.
