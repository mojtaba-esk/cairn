# GitHub Action

The composite action lives at `.github/actions/cairn-eval`. It is in this repository. It is not published to the GitHub Marketplace.

It expects Go and Postgres with pgvector. It runs `migrate up` itself. It does not start Postgres.

```yaml
name: cairn-eval
on: [pull_request]
jobs:
  eval:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - name: Postgres
        run: |
          docker compose -f deploy/docker-compose.yml up -d postgres
          for i in $(seq 1 30); do
            docker compose -f deploy/docker-compose.yml exec -T postgres pg_isready -U cairn -d cairn && break
            sleep 1
          done
          docker compose -f deploy/docker-compose.yml exec -T postgres psql -U cairn -d cairn -c "CREATE DATABASE cairn_ci OWNER cairn;" || true
          docker compose -f deploy/docker-compose.yml exec -T postgres psql -U cairn -d cairn_ci -c "CREATE EXTENSION IF NOT EXISTS vector;"
      - uses: ./.github/actions/cairn-eval
        env:
          CAIRN_DATABASE_URL: postgres://cairn:cairn@localhost:5433/cairn_ci?sslmode=disable
```

Pin third-party actions by commit SHA in real workflows, matching `.github/workflows/pr.yml`.

The PR workflow in this repo runs the same eval and gate inline.
