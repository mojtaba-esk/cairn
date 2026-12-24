# Architecture Decision Records

Accepted ADRs for Cairn (plan approved with defaults on 2026-12-20).

| ADR | Title | Decision |
|---|---|---|
| [0001](0001-license.md) | License | Apache-2.0 |
| [0002](0002-stack.md) | Core stack | Go 1.27, `net/http`, cobra, pgx, slog; pin versions when added |
| [0003](0003-sql-access.md) | SQL access | Hand-written SQL with pgx; no ORM, no sqlc in v0.1 |
| [0004](0004-migrations.md) | Migrations | goose v3, embedded SQL, `cairn migrate` |
| [0005](0005-docs-site.md) | Documentation site | Astro Starlight (MkDocs Material is EOL 2027-05-05) |
| [0006](0006-pdf-library.md) | PDF text extraction | `ledongthuc/pdf`; text PDFs only |
| [0007](0007-cli.md) | CLI framework | cobra |
| [0008](0008-fts-language.md) | Full-text search language | Default `simple`, configurable |
| [0009](0009-token-counting.md) | Token counting | Documented approximation; no tokenizer dependency in v0.1 |
| [0010](0010-git-ingest.md) | Git clone implementation | go-git v5 (pure Go; distroless has no git binary) |
| [0011](0011-mcp-sdk.md) | MCP server SDK | official `github.com/modelcontextprotocol/go-sdk` v1.9.1 |
| [0012](0012-operator-surfaces.md) | Operator surfaces | default CLI plus stdlib console and embedded `/ui` |
