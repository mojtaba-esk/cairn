# Roadmap

Cairn v0.1 focuses on a single-binary RAG server with a CI eval gate. The items below are **out of scope** for v0.1–v1.0 unless the brief changes.

## Explicitly out of scope

- Web UI beyond the CLI demo (`cairn demo`). No static demo page in v0.1.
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

- Exact tokenizer behind the existing `TokenCounter` interface
- Additional reranker implementations
- Human-labeled judge calibration reports
- Windows packaging polish
