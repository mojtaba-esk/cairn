# FAQ

**Does Cairn need a GPU?** No. The default fake providers run on CPU. Real models depend on the provider you configure.

**Can I use Anthropic for embeddings?** No. Anthropic is chat-only. Configure a separate embedder.

**Why did search say fingerprint mismatch?** The indexed chunks were embedded with a different provider, model, or dimension. Run `cairn reindex` and ingest again.

**Does Cairn watch a live cluster?** No. `cairn capture` writes a bounded snapshot from logs, Compose, Kubernetes, journald, or Prometheus. Ingest that snapshot to ask about the incident.

**Can MCP clients ingest documents?** No. `cairn mcp` is read-only: `search`, `ask`, `list_sources`, `get_chunk`, and cited-document resources.

**What happens to secrets in docs?** Default `ingest.secrets_mode` is `redact`. `skip` and `fail` are also available. See [ingest](ingest.md).
