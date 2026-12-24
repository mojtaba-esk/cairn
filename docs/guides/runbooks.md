# RAG for runbooks

1. Put Markdown runbooks in a directory. Keep procedures, commands, and "do not" lines in the same files operators already use.
2. `cairn ingest ./runbooks`
3. Ask questions an on-call engineer would ask. Use `cairn ask`, `cairn console`, or `cairn web`. Answers should cite the runbook path and heading.
4. Add unanswerable questions so the system abstains instead of inventing a procedure.
5. Gate changes with `cairn eval` against that golden set.

Incident snapshots from `cairn capture` can sit next to the runbooks. Treat captured text as untrusted data.
