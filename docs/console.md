# Console and web

`cairn ingest` and `cairn ask` are the default. `cairn console` is an optional terminal session over the same index.

| Input | Result |
|---|---|
| a question | ask and print citations |
| `:search <query>` | print retrieval hits |
| `:ingest <path\|git-url>` | ingest a directory or Git URL |
| `:sources` | list ingested sources |
| `:debug on\|off` | print retrieved chunks after each answer |
| `:new` | start a fresh chat |
| `:help` | list commands |
| `:quit` | leave the console |

Follow-up questions keep the current session. `:new` clears that history. Open the cited files and check the line ranges.

## Worked example: payments runbooks

This walkthrough uses the runbooks already in the repo.

```bash
docker compose -f deploy/docker-compose.yml up -d postgres
make build
export CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
./bin/cairn migrate up
./bin/cairn ingest examples/runbooks
./bin/cairn console
```

Ask:

```console
How do I fail over the payments database?
What must I not do during that failover?
:quit
```

This sample session used Ollama with `nomic-embed-text` and `qwen3:8b`:

```console
$ ./bin/cairn console
Cairn console. Type a question, or :help. One-shot CLI commands stay available as cairn ingest and cairn ask.
cairn> How do I fail over the payments database?
To fail over the payments database, follow these steps:

1. Fence writes on `pay-db-1.internal` by enabling read-only mode [1].
2. Confirm the replica has caught up by checking replication lag using `SELECT pg_last_wal_replay_lsn()` and ensuring it does not exceed 30 seconds [5].
3. Run `pg_promote` on `pay-db-2.internal` to promote the replica [1].
4. Point the payments API at the new primary [1].
5. Open an incident and page the database owner [1].

Do not delete the database during failover [1].
  [1] payments-db.md lines 9-20
  [5] payments-db.md lines 5-8
cairn> What must I not do during that failover?
During the failover, you must not delete the database [1].
  [1] payments-db.md lines 9-20
cairn> :quit
```

Default `fake` providers still retrieve and cite. Their answer text is extractive, so it will not match this prose.

If `doctor` reports an embedding dimension mismatch, run `cairn reindex` and ingest again. A local `cairn.yaml` is loaded unless you pass `--config`.

## Web UI

```bash
./bin/cairn web
```

Open `http://127.0.0.1:8080/ui`. Choose a chat provider and model, then press Enter to ask. Follow-up questions keep the current chat. New chat starts over. Stop or Escape cancels. Screenshots are in the [README](../README.md#ask-from-the-console-or-browser).

Browser ingest of a local directory is limited to `ingest.allowed_roots`, which defaults to the process working directory. Use `cairn ingest` or the console for paths outside that directory.
