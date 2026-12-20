# ADR 0001: License

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The build brief says Apache-2.0 unless the owner chooses otherwise. Cairn is meant to be self-hosted in companies, including air-gapped and customer environments (FDE angle). The license should allow that without copyleft obligations on the operator’s own code.

## Decision

License Cairn under **Apache-2.0**.

## Consequences

- Patent grant and NOTICE file conventions apply.
- Dependencies must be compatible with Apache-2.0 redistribution. AGPL PDF wrappers (MuPDF / go-fitz) are excluded on license grounds as well as CGO.
- `LICENSE` is added in M0.
