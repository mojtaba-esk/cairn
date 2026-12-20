# Cairn — Implementation Plan

**Status:** Approved with defaults (2026-12-20)  
**Date:** 2026-12-20  
**Brief:** [`docs/BUILD_BRIEF.md`](BUILD_BRIEF.md)

This plan is the M0 deliverable. Application code starts only after this plan and the proposed ADRs are approved.

---

## 1. Understanding

Cairn is a self-hosted RAG server in Go whose differentiator is a **CI-grade eval gate**. Operators ingest internal docs (runbooks, postmortems, API docs), ask questions, and get cited answers. After every change, `cairn eval` measures retrieval and citation quality and **fails CI on regression**.

Hero demo: *“How do I fail over the payments database?”* returns an answer cited from the runbooks. Then a deliberately degraded retriever makes the same golden set fail the gate.

Design constraints that drive the architecture:

| Constraint | Implication |
|---|---|
| One binary, one Postgres | No separate vector DB, no Redis, no message queue |
| Offline / air-gap | Providers are interfaces; default path is Ollama or any OpenAI-compatible server |
| Eval is first-class | Deterministic metrics are the default gate; LLM judges are optional and labeled noisy |
| Every answer is auditable | Chunks carry path, heading trail, line range; citations are parsed and validated |
| Boring and small | `net/http`, hand-written SQL via pgx, no framework, no ORM |

**v0.1.0 ships early:** after M3 plus the minimal M5/M6 slice (Dockerfile, compose, README, `cairn demo`). M4 (LLM judge + reranker) is not on the v0.1 critical path.

---

## 2. Architecture

```
                    ┌─────────────┐     ┌──────────────┐
   CLI (cobra) ────►│  cmd/cairn  │────►│ internal/api │◄──── REST / SSE
                    └──────┬──────┘     └──────┬───────┘
                           │                   │
                           ▼                   ▼
                    ┌─────────────────────────────────┐
                    │         internal/app            │
                    │   ingest · search · ask · eval  │
                    └───┬─────────┬─────────┬─────────┘
                        │         │         │
           ┌────────────▼──┐  ┌───▼────┐  ┌─▼──────────┐
           │ ingest/chunk  │  │retrieve│  │  generate  │
           └───────┬───────┘  └───┬────┘  └─────┬──────┘
                   │              │              │
                   ▼              ▼              ▼
           ┌──────────────────────────────────────────┐
           │              internal/store              │
           │     PostgreSQL 16+  ·  pgvector HNSW     │
           └──────────────────────────────────────────┘
                   ▲                        ▲
                   │                        │
           ┌───────┴────────┐      ┌────────┴─────────┐
           │   provider     │      │   internal/eval  │
           │ openai/ollama  │      │ metrics·gate·diff│
           │ anthropic/fake │      │ record / replay  │
           │ replay         │      └──────────────────┘
           └────────────────┘
```

Package responsibilities match the brief’s layout. `internal/app` is the only place that orchestrates a use-case. HTTP handlers and CLI commands stay thin. Providers never import store; retrieve never imports generate.

### Request paths

**Ingest (directory):** walk → filter globs → hash → skip if unchanged → parse/chunk → embed (batched, bounded concurrency) → replace chunks in one transaction → update source fingerprint.

**Search:** embed query → vector top-K + FTS top-K → RRF (k=60) → optional rerank (off) → diversity / near-dup suppression.

**Ask:** search → abstain check → pack context under token budget → generate with delimited source blocks → parse `[n]` markers → validate citations → return structured response. If abstain fires, the LLM is not called.

**Eval:** load golden YAML → for each case run search (and ask, unless retrieval-only) → score deterministic metrics → optional judge → write schema-versioned `run.json` with config fingerprint → `gate` / `diff`.

### Data model (v1)

| Table | Role |
|---|---|
| `sources` | Ingest root (dir, git, upload). Holds embedding fingerprint and ingest config hash. |
| `documents` | Path, content hash, status (`pending`/`indexed`/`failed`), error text. |
| `chunks` | Ordinal, text, heading trail, start/end line, token count, `vector(N)`, `tsvector`, embedding fingerprint. |
| `ingest_runs` | Async ingest status for the API. |
| `api_keys` | Optional hashed static keys (M2). |
| `eval_cassettes` | Not in Postgres: cassette files on disk, keyed by request hash. |

Vector dimension `N` is fixed at first migrate from config. Changing model, provider, or dimension requires `cairn reindex`. Mixing fingerprints is a 400 with a documented remediation.

### Index and retrieval defaults

- HNSW, cosine (`vector_cosine_ops`).
- GIN on `tsv`. Default FTS config: `simple` (see ADR-0008) so runbook tokens like `pg_promote` and hostnames are not stemmed away.
- Hybrid: top-K vector + top-K FTS → RRF → pack.
- pgvector `vector` is limited to 2,000 dimensions. Models above that (for example 3072-d) are rejected at startup with a clear error until a later `halfvec` ADR.

### Citation and abstain

- Markdown/HTML/text citations use source line ranges.
- PDF citations use **page number + extracted-text line range**, because PDFs have no source lines. This is documented as a limitation.
- Golden-set `expect.sources` entries are `path` or `path#heading-anchor`. Anchors are GitHub-style slugs of the heading trail.
- Abstain when fused coverage/score is below threshold, or retrieval is empty. Unanswerable golden cases assert abstention.

### Provider matrix

| Provider | Embed | Chat | Notes |
|---|---|---|---|
| OpenAI-compatible HTTP | yes | yes | Covers OpenAI, vLLM, llama.cpp, many gateways. Thin `net/http` client. |
| Ollama | yes | yes | Native API, not only the OpenAI shim. |
| Anthropic | no | yes | Official `anthropic-sdk-go`. Embeddings still require another provider. |
| Fake | yes | yes | Deterministic, used by unit/E2E/PR CI. |
| Replay | yes | yes | Reads cassettes; mismatch fails loudly. |

---

## 3. Data flow

```mermaid
flowchart TD
  subgraph ingest [Ingest]
    SRC[Source: dir / git / files] --> WALK[Walk + glob + size limits]
    WALK --> HASH{content hash unchanged?}
    HASH -->|yes| SKIP[No-op]
    HASH -->|no| PARSE[Parse MD / text / HTML / PDF]
    PARSE --> CHUNK[Heading-aware chunk + line metadata]
    CHUNK --> EMB[Embed batch]
    EMB --> TX[Replace chunks in one transaction]
    TX --> IDX[(chunks + HNSW + GIN)]
  end

  subgraph ask [Ask]
    Q[Question] --> QE[Embed query]
    QE --> V[Vector top-K]
    QE --> F[FTS top-K]
    V --> RRF[RRF fuse]
    F --> RRF
    RRF --> RR{Rerank enabled?}
    RR -->|no default| PACK[Token budget + diversity]
    RR -->|yes M4| RERANK[Reranker]
    RERANK --> PACK
    PACK --> ABS{Below abstain threshold?}
    ABS -->|yes| OUTA[abstained: true + candidates]
    ABS -->|no| GEN[LLM with delimited sources]
    GEN --> CITE[Parse and validate citations]
    CITE --> OUT[answer + citations + usage]
  end

  subgraph eval [Eval]
    GS[Golden YAML] --> RUN[Run cases live or replay]
    RUN --> MET[Deterministic metrics]
    MET --> ART[run.json + fingerprint]
    ART --> GATE{Gate vs thresholds and baseline}
    GATE -->|pass| OK[exit 0]
    GATE -->|warn| WARN[exit 2]
    GATE -->|fail| FAIL[exit 1]
  end

  IDX --> V
  IDX --> F
```

---

## 4. Cross-cutting decisions (proposed)

These are expanded in `docs/adr/`. Versions below were checked on 2026-12-20; they will be re-checked and pinned in `go.mod` when each dependency is first added.

| Topic | Proposal | ADR |
|---|---|---|
| License | Apache-2.0 | 0001 |
| Language | Go 1.27.x (`go 1.27.0` in `go.mod`, CI via `go-version-file`). Latest patch today: 1.27.5 | 0002 |
| Module path | `github.com/mojtaba-esk/cairn` | 0002 |
| HTTP / CLI / config / log | `net/http` ServeMux, cobra v1.10.2, `cairn.yaml` + `CAIRN_*`, `log/slog` | 0002 |
| Database access | pgx/v5 v5.13.0 + hand-written SQL. No ORM, no sqlc in v0.1 | 0003 |
| Migrations | goose v3.30.2, SQL files embedded, run by `cairn migrate` | 0004 |
| Docs site | Astro Starlight 0.43.x. MkDocs Material reaches EOL 2027-05-05 | 0005 |
| PDF text | `ledongthuc/pdf` (pure Go, BSD-3). Text PDFs only. pdfcpu cannot extract plain text | 0006 |
| Markdown | goldmark v2.2.0 | 0002 |
| HTML | `golang.org/x/net/html` | 0002 |
| FTS language | `simple` default, configurable | 0008 |
| Tokens | Documented rune/4 approximation; no tokenizer dependency in v0.1 | 0009 |
| Git ingest | go-git v5.19.x (stable). Distroless has no `git` binary | 0010 |
| YAML | `go.yaml.in/yaml/v4` v4.0.0 | 0002 |
| OpenAPI tests | kin-openapi (OpenAPI 3.1). Pin at M2 after re-check | 0002 |
| Integration DB | testcontainers-go postgres module + `pgvector/pgvector:pg16` | 0002 |
| Anthropic | official SDK, chat only | 0002 |

---

## 5. Risks

| ID | Risk | Impact | Mitigation |
|---|---|---|---|
| R1 | Pure-Go PDF extractors miss fonts, columns, or layout | Bad chunks, false eval failures | Scope to text PDFs; fixture corpus; mark failed docs; document limits |
| R2 | Citation line numbers drift from rendered PDF/HTML | Untrustworthy citations | Store extractor line map; PDF uses page + extracted lines |
| R3 | HNSW recall varies with corpus size and `ef_search` | Flaky hit@k | Fix `ef_search` in eval fingerprint; degraded-retriever tests; exact search option for small corpora |
| R4 | Replay cassettes churn when prompts change | Noisy CI | Cassette key includes prompt version; mismatch error tells the operator to re-record |
| R5 | Abstain thresholds are corpus-specific | Over-abstain or hallucinate | Golden set includes unanswerable cases; thresholds in config; gate on `abstention_accuracy` |
| R6 | SSRF via git/URL ingest | Cloud metadata / internal scan | Resolve DNS, block private/link-local/metadata, re-check redirects, optional allowlist |
| R7 | Prompt injection via retrieved docs | Data leak or policy bypass | Delimited quoted sources; honest `docs/security.md`; not claimed solved |
| R8 | pgvector 2,000-d cap | Some embedding models unusable | Reject at startup; document; `halfvec` later |
| R9 | `make ci` too heavy for PRs | Slow contributor loop | Fake LLM for PR E2E; live Ollama nightly only; integration tests need Docker |
| R10 | Coverage targets (≥80% / ≥90%) | Late scramble | Track from M1; gate in CI from M3 |
| R11 | Competitive README claims go stale | Dishonest docs | Re-verify each project README at M6; no claim without a dated check |
| R12 | Local toolchain is Go 1.25.7 (EOL) | Cannot build 1.27 module | Install Go 1.27.5 before M0 coding |
| R13 | Scope of M1–M6 vs calendar | Slip | Ship v0.1 after M3 + thin packaging; M4 optional |
| R14 | In-memory rate limit | Useless with multiple replicas | Document single-instance limitation |
| R15 | Demo corpus too small for `min_cases: 30` | Demo gate refuses to run | Demo uses its own gate file with a lower `min_cases`; production default stays 30 |

---

## 6. Milestone plan

Estimates assume one engineer, familiar with Go, with Docker available. They are planning ranges.

### M0 — Plan and skeleton (2–3 days)

**Already in this step:** `docs/PLAN.md`, proposed ADRs, `docs/BUILD_BRIEF.md`.

**After approval:**

- Repo skeleton matching the brief layout (empty packages with `doc.go`).
- `AGENTS.md`, `.cursor/rules/*.mdc`.
- Makefile targets that exist even if some are stubs that fail loudly until implemented: `build`, `test`, `test-integration`, `test-e2e`, `eval`, `eval-live`, `lint`, `fmt`, `vuln`, `bench`, `docs`, `docker`, `ci`, `demo`.
- `golangci-lint` v2 config with the required linters.
- CI skeleton: lint + unit on PR.
- `LICENSE` (Apache-2.0), stub `README.md`, `docs/ROADMAP.md` with out-of-scope items.
- `go.mod` with module path; Go 1.27.

**Done when:** plan approved, `make ci` runs green on the empty skeleton.

### M1 — Core pipeline (10–14 days)

Config load/validate, goose migrations, store, fake + OpenAI-compatible + Ollama providers, Markdown/text chunkers, directory ingest, vector + FTS + RRF, `cairn ingest`, `cairn ask` (no streaming), citations, abstain. Unit + integration tests.

**Done when:** ingest `examples/` corpus and get a cited answer with Ollama and with the fake provider.

### M2 — API and ops (10–14 days)

REST + OpenAPI 3.1 + contract tests, SSE, auth, limits, health/ready/metrics, slog + OTel, HTML/PDF/Git ingest with SSRF and path-traversal guards, idempotent re-ingest, `cairn reindex`. Failure-mode tests: provider outage, corrupt PDF.

**Done when:** contract tests pass; those failure-mode tests pass.

### M3 — Eval system (12–16 days)

Golden YAML, deterministic metrics, `run.json`, record/replay, gate, diff, Markdown report, degraded-retriever tests, `cairn eval *`, GitHub Action, Ragas-compatible export, Cairn golden set (≥40 cases).

**Done when:** gate fails for every degraded retriever and passes for baseline; eval replay runs on a PR.

**v0.1.0 reachable here** if we also land a Dockerfile, compose file, README quickstart, and `cairn demo`. I will flag this explicitly at the end of M3.

### M4 — LLM judge + reranker (4–6 days)

Optional, off by default. Faithfulness and answer relevance, temperature 0, separate judge model, cache by input hash, versioned rubrics, documented limits. One reranker behind the interface.

**Done when:** judge results cache and replay; docs state limitations.

### M5 — Packaging and E2E (8–12 days)

Distroless non-root image, compose (optional Ollama profile), Helm + `kind`, GoReleaser, SBOM + cosign, full Go E2E, nightly live workflow, load smoke test, `make bench` script.

**Done when:** fresh-machine quickstart < 5 minutes; Helm install ready on `kind`.

### M6 — Docs, demo, launch (8–12 days)

Starlight site, generated config/CLI/API docs, Python example + notebook, community files, good-first-issues, launch drafts, security review, tag v0.1.0. Comparison table re-verified.

**Done when:** Definition of Done in the brief is checked.

**Total (M0–M6):** about 8–12 weeks. **v0.1 thin slice after M3:** about 5–7 weeks from approval.

---

## 7. Testing strategy (how the brief maps onto milestones)

| Level | Starts | Notes |
|---|---|---|
| Unit + property + fuzz | M1 | Chunkers, RRF, citations, config, later metrics/gate/SSRF |
| Integration (testcontainers) | M1 | Real pgvector; `-short` skips |
| Contract (OpenAPI) | M2 | kin-openapi against handlers |
| E2E | M5 for full stack; thin compose smoke can land with v0.1 | Fake LLM on PRs |
| AI eval replay | M3 | Dogfood golden set |
| Race / goleak | M1 onward | `go test -race` in CI |
| vuln / container scan | M0 vuln; M5 image scan | |

No skipped test without an issue link. No real network or API keys on fork PRs.

---

## 8. Open questions

Please answer these with the plan approval. Defaults in parentheses are what I will implement if you say “use defaults”.

1. **Module path / GitHub.** Brief says `github.com/mojtaba-esk/cairn`. Confirm org, repo name, and whether I should `git init` in M0. *(Default: that module path; init git in M0; do not create a remote unless asked.)*

2. **Commits.** Brief asks for small conventional commits. Your standing rule is to commit only when asked. *(Default: I will not commit unless you ask, including during M0.)*

3. **CLI ingest path.** Brief allows DB-direct or API. *(Default: CLI talks to Postgres directly so `cairn ingest` works without a running server; API is the network surface.)*

4. **Docs site.** Brief says MkDocs Material or equivalent. Material is EOL 2027-05-05. *(Default: Starlight. Alternative: Zensical, still 0.x.)*

5. **SQL access.** Brief allows hand-written SQL or sqlc. *(Default: hand-written pgx. Schema is small.)*

6. **FTS default.** `simple` vs `english`. *(Default: `simple` for runbooks and identifiers.)*

7. **Demo gate vs `min_cases: 30`.** *(Default: demo uses a dedicated `cairn.eval.yaml` with a lower `min_cases`; the documented production default remains 30.)*

8. **Embedding dimension cap.** *(Default: support pgvector `vector` up to 2000 dims; reject larger models at startup.)*

9. **Anthropic embeddings.** Anthropic has no embedding API in this plan. *(Default: Anthropic is chat-only; operator must configure an embedder.)*

10. **Minimal static demo page.** Listed as the boundary of “Web UI” out of scope. *(Default: no web UI in v0.1, including a static demo page. CLI `cairn demo` is the demo.)*

11. **API key storage.** *(Default: hashes in Postgres; bootstrap from env; never log keys.)*

12. **Go on this machine.** Host currently has `go1.25.7`, which is EOL. *(Default: M0 documents Go 1.27.5 as required; I will not silently compile with 1.25.)*

13. **Public corpus for the dogfood golden set.** Brief asks for a permissively licensed public corpus plus Cairn’s own docs. *(Default: write a small original runbook corpus under `examples/runbooks` with a clear license, plus Cairn docs. No third-party corpus until license is checked.)*

14. **Postgres version in compose.** Brief says 16+. pgvector 1.0.0 supports 15+. *(Default: Postgres 16 + pgvector 1.0.x image.)*

---

## 9. Out of scope (goes to `docs/ROADMAP.md` in M0)

Web UI beyond a possible static demo page, multi-tenancy, OCR / scanned PDFs, GraphRAG, agent frameworks, connector zoo, fine-tuning, user management / SSO, archive/zip ingest, `halfvec` / >2000-d embeddings, distributed rate limiting.

---

## 10. Approval

Reply with **approved**, **approved with defaults**, or a list of changes. After approval I will start **M0 only**: skeleton, `AGENTS.md`, Cursor rules, Makefile, lint, CI skeleton. I will stop again when `make ci` is green.
