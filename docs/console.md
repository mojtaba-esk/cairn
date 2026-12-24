# Interactive console

`cairn console` is an optional terminal session over the same index as `cairn ask`. The default remains the one-shot CLI: `cairn ingest` and `cairn ask`.

Inside the console:

| Input | Result |
|---|---|
| a question | ask the indexed corpus and print citations |
| `:search <query>` | print retrieval hits |
| `:ingest <path\|git-url>` | ingest a directory or Git URL |
| `:sources` | list ingested sources |
| `:debug on\|off` | print retrieved chunks after each answer |
| `:new` | start a fresh chat with no history |
| `:help` | list commands |
| `:quit` | leave the console |

Follow-up questions keep the current console session. `:new` clears that history.

Answers cite `path` and line range. Open those files and check the cited lines. If the sources do not support the question, Cairn should abstain or say the sources do not contain the answer.

## Worked example: celestia-app

This walkthrough indexes the public [celestia-app](https://github.com/celestiaorg/celestia-app) repository and asks upgrade questions in the console. Use a real chat model if you want prose like the transcript below. Fake providers still retrieve and cite, but the answer text is extractive.

### 1. Start Cairn

```bash
cd cairn
docker compose -f deploy/docker-compose.yml up -d postgres
make build
export CAIRN_DATABASE_URL=postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
./bin/cairn migrate up
./bin/cairn doctor
```

`doctor` must print `PASS` for `embed_dim`. If it reports `embedding dimension is 384 but config wants 768`, the database still has a fake-provider index and `cairn.yaml` is set to Ollama. Either keep one provider for that database, or run:

```bash
./bin/cairn reindex
```

Then ingest again. `reindex` clears chunks.

If a local `cairn.yaml` exists, every command loads it unless you pass `--config`. A local Ollama setup looks like this:

```yaml
embed:
  provider: ollama
  model: nomic-embed-text
  base_url: http://127.0.0.1:11434
  dim: 768
chat:
  provider: ollama
  model: qwen3:8b
  base_url: http://127.0.0.1:11434
```

Pull those models in Ollama first. Changing embed model or dimension after ingest needs `cairn reindex` and a fresh ingest.

### 2. Clone and ingest celestia-app docs

```bash
git clone https://github.com/celestiaorg/celestia-app.git /tmp/celestia-app
./bin/cairn ingest /tmp/celestia-app/docs
```

Citation paths are relative to the directory you ingest. Indexing `docs/` produces paths such as `architecture/adr-018-network-upgrades.md`, which match the sample session.

To also index Go, YAML, and root files such as `AGENTS.md`:

```bash
./bin/cairn ingest /tmp/celestia-app
```

A full-repo Ollama ingest can take a long time. Files larger than `ingest.max_file_bytes` (8 MiB by default) are skipped. Re-running ingest skips files whose content hash is unchanged.

Cairn can clone the Git URL itself. That indexes the whole tree, so citations include a `docs/` prefix:

```bash
./bin/cairn ingest https://github.com/celestiaorg/celestia-app.git
```

### 3. Start the console

```bash
./bin/cairn console
```

Ask questions an operator would ask. Then open the cited files and confirm the line ranges.

Useful checks:

```console
:sources
:search x/signal upgrade
tell me how celestia upgrade works
does celestia upgrade mechanism need Cosmovisor?
:quit
```

### 4. Sample session

This is a real console session after `celestia-app` was ingested with a local Ollama chat model. Citation paths are relative to the ingested `docs/` tree. The Cosmovisor follow-up also cited root `AGENTS.md` from a repo ingest.

```console
$ ./bin/cairn console
Cairn console. Type a question, or :help. One-shot CLI commands stay available as cairn ingest and cairn ask.
cairn> what can you do?
I can retrieve information from the provided sources, answer questions based on the content of those sources, and provide explanations derived from the indexed materials. I can also assist in understanding technical processes, such as those described in the audit document, and follow specific guidelines for working on tasks and searching for information. If the question requires knowledge beyond the indexed sources, I will indicate that I do not have the necessary information.
cairn> tell me how celestia upgrade works
The Celestia upgrade mechanism is designed to ensure minimal downtime, full chain backwards compatibility, and the ability for non-validators to easily exit the system [3]. Upgrades are coordinated using the `x/signal` module, which allows validators to signal their intent to upgrade to a new version. Once 5/6+ of the voting power have signalled, the upgrade is ready, with a hard coded delay between confirmation and execution to the new state machine [4]. The upgrade height and version can be queried using specific commands [4].
  [3] architecture/adr-018-network-upgrades.md lines 14-21
  [4] release-notes/release-notes.md lines 501-527
cairn> does it need cosmovisor?
The question about whether "cosmovisor" is needed is not directly addressed in the provided sources. However, based on the content of the sources, it appears that the implementation described is related to the Celestia chain and its modules, such as the Quantum Gravity Bridge module, which is part of the Celestia chain. The sources do not mention the use of "cosmovisor" or any specific requirement for it. Therefore, based on the indexed sources, it is not possible to determine if "cosmovisor" is needed.
cairn> does celestia upgrade mechanism need Cosmovisor?
The Celestia upgrade mechanism does not require Cosmovisor. The upgrade process in Celestia is coordinated through the `x/signal` module, which allows validators to signal their intent to upgrade to a new version. Once a sufficient quorum of validators has signaled, the upgrade is executed with a hard-coded delay to ensure minimal downtime and smooth transition [2]. The upgrade process is designed to be compatible with previous versions of the chain, ensuring that the latest software version can process all transactions from the chain's genesis [1]. The upgrade mechanism is implemented within the Celestia framework, which is a fork of the Cosmos SDK, and does not rely on external tools like Cosmovisor [5].
  [2] release-notes/release-notes.md lines 501-527
  [1] architecture/adr-018-network-upgrades.md lines 14-21
  [5] AGENTS.md lines 44-47
cairn> :quit
```

How to read that session:

1. `tell me how celestia upgrade works` cites `architecture/adr-018-network-upgrades.md` lines 14-21 and `release-notes/release-notes.md` lines 501-527. Those passages describe the upgrade requirements and `x/signal`.
2. The short Cosmovisor question did not retrieve a direct hit, so the model said the sources do not settle it.
3. The more specific question `does celestia upgrade mechanism need Cosmovisor?` retrieved the upgrade docs again. `AGENTS.md` lines 44-47 describe celestia-app as Cosmos SDK-based. They do not mention Cosmovisor. Treat that Cosmovisor sentence as a model claim and check the cited files. Cairn's contract is the citation and the source text.
4. `:quit` leaves the console. One-shot `cairn ask "..."` still works afterwards.

## Web UI

The same index can be queried in a browser:

```bash
./bin/cairn web
```

Open `http://127.0.0.1:8080/ui`. Choose a chat provider and model in the top bar. Press Enter to ask. Up arrow puts the latest prompt back in the chat box. Follow-up questions keep the current chat context, including earlier questions and answers. New chat starts a fresh thread. The page renders the answer as readable text, lists citations, and shows whether Cairn is embedding, searching, or waiting for the chat model, with elapsed seconds. Stop or Escape cancels the in-flight request. A refresh keeps the conversation in that browser tab and marks an interrupted question so you can ask again. Use the theme button for dark mode. Screenshots of a cited answer and a follow-up are in the [README](../README.md#web-chat). `cairn serve` stays API-only unless you pass `--ui`. Browser ingest of a local directory is limited to `ingest.allowed_roots` (the process working directory by default). Use `cairn ingest` or the console for paths outside that jail, such as `/tmp/celestia-app`.
