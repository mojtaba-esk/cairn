# Your RAG has no tests. Here's a gate that fails your CI

Outline:

1. Retrieval regressions are silent until an on-call engineer gets a wrong runbook.
2. Cairn stores citations and a golden set next to the server.
3. Demo: healthy eval passes; degraded retriever fails the gate.
4. Deterministic metrics first; LLM judges optional and labeled noisy.
5. Quickstart with fake providers and Postgres.
