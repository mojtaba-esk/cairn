# Why Cairn / when not to use Cairn

## Use Cairn when

- You want a small self-hosted RAG server over runbooks and internal docs.
- Answers must cite path, heading, and lines, or abstain.
- Retrieval quality must fail CI through a deterministic eval gate.
- Postgres with pgvector is already an acceptable dependency.

## Do not use Cairn when

- You need a connector catalog (Drive, Slack, Notion) or an agent framework.
- You need a multi-user chat product with SSO.
- You need OCR for scanned PDFs.
- You cannot run Postgres.

Cairn does not collect live logs or metrics by itself. `cairn capture` writes a bounded snapshot that you then ingest.

A side-by-side competitor matrix is kept out of this repository on purpose.
