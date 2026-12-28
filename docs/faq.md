# FAQ

**Does Cairn need a GPU?** No. The CLI demo uses fake providers on CPU. Compose starts Ollama on CPU with the host models `qwen3-embedding:0.6b` and `qwen3.5:9b`. A GPU is optional and only helps if your Ollama runtime can use it.

**Can I use Anthropic or OpenCode for embeddings?** No. Those chat providers need a separate embedder such as Ollama or OpenAI.

**Why did search say fingerprint mismatch?** The indexed chunks were embedded with a different provider, model, or dimension. Run `cairn reindex` and ingest again.

**Does Cairn watch a live cluster?** No. `cairn capture` writes a bounded snapshot. Ingest that snapshot to ask about the incident.

**Can MCP clients ingest documents?** No. `cairn mcp` is read-only.

**What happens to secrets in docs?** Default `ingest.secrets_mode` is `redact`. See [ingest](ingest.md).

**Do I have to use the one-shot CLI?** No. `cairn console` and `cairn web` use the same index. See [console.md](console.md).
