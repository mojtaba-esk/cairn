# FAQ

**Does Cairn need a GPU?** No. The default fake providers run on CPU. Real models depend on the provider you configure.

**Can I use Anthropic or OpenCode for embeddings?** No. Those chat providers need a separate embedder such as Ollama or OpenAI.

**Why did search say fingerprint mismatch?** The indexed chunks were embedded with a different provider, model, or dimension. Run `cairn reindex` and ingest again.

**Does Cairn watch a live cluster?** No. `cairn capture` writes a bounded snapshot. Ingest that snapshot to ask about the incident.

**Can MCP clients ingest documents?** No. `cairn mcp` is read-only.

**What happens to secrets in docs?** Default `ingest.secrets_mode` is `redact`. See [ingest](ingest.md).

**Do I have to use the one-shot CLI?** No. `cairn console` and `cairn web` use the same index. See [console.md](console.md).
