# FAQ

**Does Cairn need a GPU?** No. The default fake providers run on CPU. Real models depend on the provider you configure.

**Can I use Anthropic or OpenCode for embeddings?** No. Those chat providers need a separate embedder such as Ollama or OpenAI.

**Why did search say fingerprint mismatch?** The indexed chunks were embedded with a different provider, model, or dimension. Run `cairn reindex` and ingest again.

**Does Cairn watch a live cluster?** No. `cairn capture` writes a bounded snapshot from logs, Compose, Kubernetes, journald, or Prometheus. Ingest that snapshot to ask about the incident.

**Can MCP clients ingest documents?** No. `cairn mcp` is read-only: `search`, `ask`, `list_sources`, `get_chunk`, and cited-document resources.

**What happens to secrets in docs?** Default `ingest.secrets_mode` is `redact`. `skip` and `fail` are also available. See [ingest](ingest.md).

**Do I have to use the one-shot CLI?** No. `cairn ingest` and `cairn ask` stay the default. `cairn console` is an interactive terminal session. Follow-up questions keep that session. `:new` starts a fresh console chat. `cairn web` serves a chat UI at `/ui`. Choose a chat provider and model in the top bar. Press Enter to ask. Up arrow recalls the latest prompt. Follow-ups keep the current chat. New chat starts over. Stop or Escape cancels a request. A `celestia-app` walkthrough is in [console.md](console.md).
