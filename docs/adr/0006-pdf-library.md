# ADR 0006: PDF text extraction

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

Cairn must ingest text-based PDFs. The brief requires pure-Go options evaluated by license and maintenance, with limitations documented. OCR and scanned PDFs are out of scope.

Checked on 2026-12-20:

| Library | License | Pure Go | Plain-text extract | Notes |
|---|---|---|---|---|
| `ledongthuc/pdf` | BSD-3-Clause | yes | yes (`GetPlainText`, row grouping) | Fork of `rsc/pdf`. Maintained enough to take PRs in late 2026. Quality varies on real-world files. |
| pdfcpu | Apache-2.0 | yes | **no** | Extract dumps PDF content streams, not plain text. Maintainer has deferred text extraction (issue 122). |
| UniPDF | commercial | yes | yes | License key; unfit for an Apache-2.0 OSS default. |
| go-fitz / MuPDF | AGPL | no (CGO) | yes | Breaks single static binary and Apache-2.0 compatibility. |
| go-pdfium | BSD-style | no or WASM | yes | Native/WASM surface we do not want. |

## Decision

Extract text with **`github.com/ledongthuc/pdf`**. Support **text PDFs only**. Corrupt, empty, or encrypted PDFs mark that document `failed` and do not abort the rest of the ingest. Citations for PDFs use page number plus extracted-text line range.

## Consequences

- Some real-world PDFs will extract poorly. Docs and the threat model say so. Eval fixtures use known-good text PDFs.
- We isolate PDF parsing behind `internal/chunk` so a better pure-Go extractor can replace it later.
- Pin the module version at M2 after reading the then-current source; the library uses pseudo-versions rather than semver tags.
