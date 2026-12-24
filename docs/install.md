# Install

Checked on 2026-12-20 on this workstation (Linux amd64, Go 1.27.5, Docker, Helm 3.19.4). The GitHub repository is private, so public `go install`, GHCR pulls, Homebrew, and a published Helm repo were **not** verified.

## Local checkout (`go install ./cmd/cairn`)

```bash
git clone <this-repo>
cd cairn
go install ./cmd/cairn
cairn version
```

Verified: `go install ./cmd/cairn` into a temp `GOBIN` printed `dev`.

`go install github.com/mojtaba-esk/cairn/cmd/cairn@latest` failed here because the module is private and git had no credentials.

## Release binaries

Tagged releases are built by GoReleaser (`.goreleaser.yml`) for linux/darwin amd64/arm64. No GitHub Release exists yet, so this path is unverified. After a release:

```bash
# download the archive for your OS/arch, then
tar -xzf cairn_*.tar.gz
./cairn version
```

## Container image

```bash
docker build -t cairn:dev -f deploy/Dockerfile .
docker run --rm -e CAIRN_DATABASE_URL=... -e CAIRN_SERVER_ADDR=:8080 -p 8080:8080 cairn:dev serve
```

Verified: image `cairn:ci` served `/healthz` and `/readyz` against the migrated `cairn_ci` database.

GHCR is not published. Do not `docker pull ghcr.io/...` until a release workflow has pushed an image.

## Docker Compose

```bash
docker compose -f deploy/docker-compose.yml up --build
```

`cairn serve` applies migrations on start. The Compose file defaults to fake providers and host port 8080.

On this machine the existing Compose volume still held a 768-d index, so `docker compose ... up cairn` with the default 384-d fake config exited with `embedding dimension is 768 but config wants 384`. A fresh Compose project on ports 5434/8081 reached `/readyz` `{"status":"ready"}`. A leftover volume needs `cairn doctor` / `cairn reindex` or a new volume. See [troubleshooting](troubleshooting.md).

## Helm

```bash
helm template cairn deploy/helm/cairn
```

Verified: `helm template` rendered 95 lines. The chart is not published to a chart repository. `helm upgrade --install` needs a cluster and a reachable image; that was not run here.

## Homebrew

There is no tap. A formula cannot be installed until a release archive and checksums exist.
