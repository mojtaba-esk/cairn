# FAQ

**Does Cairn need a GPU?** No. The default fake providers run on CPU. Real models depend on the provider you configure.

**Can I use Anthropic for embeddings?** No. Anthropic is chat-only. Configure a separate embedder.

**Why did search say fingerprint mismatch?** The indexed chunks were embedded with a different provider, model, or dimension. Run `cairn reindex` and ingest again.
