# Roadmap

Cairn v0.1 focuses on a single-binary RAG server with a CI eval gate. The items below are **out of scope** for v0.1–v1.0 unless the brief changes.

## Explicitly out of scope

- Multi-user chat product with SSO. Local `cairn web` and `cairn console` are operator surfaces, not a hosted chat service.
- Multi-tenancy
- OCR and scanned PDFs
- GraphRAG
- Agent frameworks
- Connector zoo (Slack, Confluence, Drive, Notion)
- Fine-tuning
- User management and SSO
- Archive / zip ingest
- `halfvec` and embedding dimensions above 2000
- Distributed / multi-replica rate limiting

## Possible later work

- Optional `source_id` filter on search and ask
- HMAC-peppered API keys and a `cairn keys generate` command
- Exact tokenizer behind the existing `TokenCounter` interface
- Additional reranker implementations
- Human-labeled judge calibration reports
- Windows packaging polish
- Hosted HTML docs site generated from `docs/`
