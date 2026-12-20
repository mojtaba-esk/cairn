# Show HN: Cairn – a self-hosted RAG server that fails CI on retrieval regressions

Cairn is a Go binary plus Postgres/pgvector. It ingests runbooks, answers with citations, and ships `cairn eval` so a retrieval regression fails the build.

Demo corpus and degraded-retriever tests are in the repo. Feedback on the golden-set format is welcome.
