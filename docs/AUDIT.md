# Cairn Phase 0 audit

Date: 2026-12-20  
Commit audited: `f24965d` (`main`, GitHub CI run `50659076783` succeeded)  
Auditor environment: Linux, Go 1.27.5, Docker 29.2.1, Compose Postgres on host port 5433

This document is the Phase 0 deliverable from the improvement brief. No W1–W10 feature work is included. Two local bugs found during the audit were fixed in the working tree and are listed in section 8.

## 1. Current state

Cairn v0.1 is a single-binary Go RAG server: ingest Markdown/text/HTML/text PDF/directories/Git, hybrid pgvector HNSW + Postgres FTS + RRF, cited answers, abstention, REST/SSE, and a deterministic eval gate with record/replay.

It answers from files that a human already exported. It does not collect logs, metrics, or traces from a running system. Default providers are fake, so a clean checkout can demo without API keys. Real answers need Ollama or an OpenAI-compatible endpoint.

GitHub CI on `f24965d` is green. Local `make ci` on a developer machine is not equivalent to GitHub CI when a gitignored `cairn.yaml` or a leftover Postgres volume is present.

`docs/results/` does not exist. No validation campaign artifact has been published.

## 2. Brief and repo conflicts

| Topic | Improvement brief | Repo / prior decisions |
|---|---|---|
| Spec location | Read `docs/BUILD_BRIEF.md` | That file is gitignored. The readable copy is `local/BUILD_BRIEF.md`. |
| Save the prompt | Save as `docs/IMPROVEMENT_BRIEF.md` | Instruction files stay in `local/` and off GitHub. |
| Honest comparison | README comparison table, re-verified | Comparison notes live in `local/honest-comparison.md` and were kept off GitHub on purpose. |
| Phase 0 stop | Audit, then wait | Followed. Feature work has not started. |
| `docs/AUDIT.md` | Required | Written here as the requested product audit. |

## 3. Spec compliance vs BUILD_BRIEF

Status key: **done**, **partial**, **missing**, **deviated**.

### Product and stack

| Item | Status | Evidence |
|---|---|---|
| Single binary + Postgres/pgvector | done | `cmd/cairn`, `deploy/docker-compose.yml` |
| `net/http` ServeMux, no web framework, no ORM | done | `internal/api/api.go`, `internal/store/store.go` |
| Config `cairn.yaml` + `CAIRN_*` | done | `internal/config/config.go`. Env overrides YAML, including `CAIRN_DATABASE_URL`. |
| slog, Prometheus, optional OTLP | partial | `internal/obs/obs.go`. Trace spans named in the brief (`ingest`, `retrieve.vector`, `fuse`, `generate`) are not created. |
| Markdown/HTML/PDF/Git ingest | done | `internal/chunk`, `internal/ingest` |
| Hybrid retrieval + RRF + diversity + packing | done | `internal/retrieve/retrieve.go`. Diversity default is 6, brief sketch used 3. |
| Citations and abstention | done | `internal/generate/generate.go`, `internal/app/app.go` |
| Fake / Ollama / OpenAI-compat / Anthropic chat | done | `internal/provider/` |
| Go 1.27+ | done | `go.mod` pins `1.27.5` |

### Data model and retrieval

| Item | Status | Evidence |
|---|---|---|
| Tables `sources`, `documents`, `chunks`, `ingest_runs` | done | `internal/store/migrations/00001_init.sql` |
| CLI ingest writes `ingest_runs` | missing | CLI `ingest` calls `IngestPath` directly. Only `POST /v1/sources/{id}/ingest` creates runs (`internal/api/api.go`). |
| Idempotent re-ingest | done | hash includes `chunk.IndexVersion` (`internal/ingest/ingest.go`) |
| Fingerprint `provider\|model\|dim` | done | search rejects mixed fingerprints (`internal/app/app.go`) |
| Dim change requires reindex | done | `EnsureDim` / `ResetDim` / `cairn reindex` |
| Heading-aware chunks and citation metadata | done | `internal/chunk/chunk.go`. Index text includes path + heading trail. |
| Abstain without calling the LLM | done | `generate.ShouldAbstain` |
| Prompt-injection delimited sources | done | `generate.BuildPrompt`. Limitation documented in `docs/security.md`. |

### API and CLI

| Item | Status | Evidence |
|---|---|---|
| REST routes, health, metrics, SSE, debug | done | `internal/api/api.go`, `api/openapi.yaml` |
| OpenAPI contract tests | partial | `internal/api/contract_integration_test.go` checks health, ready, and create source. Ask/search/SSE/auth paths are not contract-checked. |
| Hashed API keys, constant-time compare, in-memory rate limit | done | `internal/api/api.go`. `/metrics` is unauthenticated. |
| RFC 9457 problem+json | done | `writeProblem` |
| CLI commands in the brief | done | `version`, `init`, `migrate`, `serve`, `ingest`, `ask`, `demo`, `eval *`, plus `reindex` |
| `cairn serve` graceful shutdown | missing | `ListenAndServe` only (`cmd/cairn/main.go`) |
| Retriever interface returns `[]Hit` | deviated | returns `[]store.Chunk` with provenance fields on the chunk |

### Security and supply chain

| Item | Status | Evidence |
|---|---|---|
| SSRF checks, DNS re-check, redirect re-check | done | `internal/ssrf/ssrf.go` |
| Path traversal guard | done | `internal/ingest/ingest.go` |
| Symlink policy | partial | skipped unless `follow_symlinks`. Following a symlink can read outside the ingest root. Documented in `docs/security.md` only as skip-by-default. |
| Distroless non-root image | done | `deploy/Dockerfile`. Compose `cairn` service is read-only. |
| govulncheck | done | `make vuln`, PR workflow |
| gitleaks, image scan, signed release | done (W8) | PR workflow runs gitleaks, Trivy, and a reproducible-build check. Release signs `checksums.txt` with cosign. |
| Actions pinned by SHA | done | `.github/workflows/*.yml` |
| Dependabot | done | `.github/dependabot.yml` |
| `SECURITY.md`, threat model | done | `SECURITY.md`, `docs/threat-model.md` |

### Eval system

| Item | Status | Evidence |
|---|---|---|
| Golden YAML v1, ≥40 cases | done | `eval/set.yaml` has 42 cases, including unanswerable |
| Deterministic metrics | done | hit@k, recall@k, MRR, nDCG, citation metrics, must_contain, abstention, latency |
| Token usage and cost in the gate artifact | partial | chat usage is collected on ask; eval run metrics do not publish tokens or cost |
| LLM judge optional and labeled noisy | partial | `internal/eval/judge.go`, `docs/eval.md`. Judge uses the same chat backend unless configured otherwise. No human calibration run. |
| Record/replay | done | `internal/provider/replay.go`. Cassettes are gitignored, so CI records live then replays in the same job. |
| Gate 0/1/2, diff, min_cases | done | `internal/eval/gate.go`, `eval/cairn.eval.yaml` |
| Degraded-retriever tests | done | `internal/eval/degraded_integration_test.go` |
| GitHub Action | partial | `.github/actions/cairn-eval/action.yml` exists. PR workflow runs eval inline and does not post a PR comment. Action expects Postgres/providers already available. |
| Ragas export | partial | `cairn eval export` writes `question` + joined `must_contain` as `ground_truth`. It does not export answers, contexts, or citations. |
| Case `pass` ignores must_contain | deviated | `runCase` marks pass from hit@k and abstention only (`internal/eval/eval.go`) |

### Testing, CI, docs, release

| Item | Status | Evidence |
|---|---|---|
| Unit / integration / e2e / eval targets | done | `Makefile` |
| Race detector | done | unit, integration, e2e use `-race` |
| goleak | missing | no `goleak` dependency or tests |
| Property tests (`rapid`) | done | chunker and RRF |
| Fuzz parsers | partial | `FuzzText`, `FuzzCitations`. No fuzz for HTML/PDF/config/FTS query. |
| Skipped tests | done | no `t.Skip` |
| Coverage ≥80% overall, ≥90% eval/retrieve | missing | see section 4 |
| Nightly live Ollama eval | missing | `.github/workflows/nightly.yml` runs extended fuzz + unit only |
| Helm chart | partial | `deploy/helm/cairn`. No `kind` install test. |
| Load smoke test | missing | no vegeta/k6 target |
| Docs site | missing | ADR 0005 chose Starlight. `docs/site` is absent. `make docs` is a no-op without it. |
| README 60-second quickstart | partial | commands work on a clean fake-provider checkout. No badges, no published campaign numbers, no comparison table. |
| `doc.go` and Example tests | missing | none |
| Python example | done | `examples/python/ask.py`, notebook |
| Community files | done | LICENSE, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, GOVERNANCE, issue/PR templates, `docs/good-first-issues.md`, launch drafts |
| `CHANGELOG.md` | partial | still only the initial unreleased note |
| Definition of done: demo < 5 minutes | partial | warm-cache clean checkout reached a cited answer in 3.11s and finished demo in 3.16s. Cold image pull was not re-measured. Failure modes on a reused volume are in section 5. |

## 4. Quality status

Commands below were run on 2026-12-20 against `f24965d`, plus the two working-tree fixes in section 8.

| Command | Result | Notes |
|---|---|---|
| `make lint` | pass | 0 issues |
| `make test` | pass | `go test -short -race -count=1 ./...` |
| `make test-integration` | pass | store/app/eval/api/ingest/retrieve |
| `make test-e2e` before e2e config isolation | **fail** | local `cairn.yaml` pointed at Ollama; demo gate `must_contain=0.875` vs pass `0.950` |
| `make test-e2e` after isolation | pass | 5/5 repeats passed, ~4.4s each |
| Isolated fake eval (`eval/set.yaml`, 42 cases) | pass | live and replay matched |
| `make eval` on this machine | not CI-equivalent | Compose volume holds `ollama\|nomic-embed-text\|768`; default fake config wants dim 384 |
| `make vuln` | pass | earlier in this audit |
| GitHub PR CI | pass | `f24965d`, 6m17s |
| Unit suite 5 times | pass | 5/5 |
| E2E suite 5 times (isolated) | pass | 5/5 |
| Skipped tests | none | |
| goleak | not run | not wired |
| Race | enabled | unit/integration/e2e |

### Isolated fake-provider eval metrics

These numbers come from `/tmp/cairn-audit-eval/runs/latest.json` during this audit. They are **not** published README numbers.

| Metric | Value |
|---|---|
| hit_at_5 | 1.000 (42/42) |
| mrr | 0.945 |
| ndcg_at_5 | 0.960 |
| citation_validity | 1.000 |
| citation_correctness | 0.976 |
| abstention_accuracy | 1.000 |
| must_contain | 0.929 (39/42) |
| must_not_contain | 1.000 |

must_contain misses on the fake chat:

- `payments-api-deploy`: expected `10% canary`; fake chat returned the Timeouts section.
- `kafka-dlq`: expected `payments.events.dlq`; fake chat returned the Kafka intro (`payments.events`).
- `auth-signing-key-name`: expected `auth-signing-2026`; fake chat returned the key-rotation section.

hit@5 still passed, so the right document was retrieved and the generator/fake chat cited the wrong chunk. The production gate currently allows must_contain 0.90, so 0.929 still passes.

### Coverage

Unit (`go test -short -cover`):

| Package | Coverage |
|---|---|
| chunk | 76.9% |
| config | 73.9% |
| eval | 63.3% |
| generate | 91.4% |
| ingest | 19.4% |
| provider | 70.1% |
| retrieve | 73.2% |
| ssrf | 68.2% |
| token | 100% |
| api, app, store, obs, cmd/cairn | 0% unit |
| **unit total** | **40.0%** |
| coverpkg `./internal/...` | 45.3% |

Integration (`-tags=integration -cover`):

| Package | Coverage |
|---|---|
| eval | 90.3% |
| retrieve | 87.7% |
| app | 50.8% |
| store | 46.6% |
| api | 27.3% |
| ingest | 19.4% |
| **those packages combined** | **55.2%** |

The brief targets are not met. `eval` reaches 90% only with integration tests. `retrieve` is 87.7% with integration tests.

## 5. First-run timing and friction log

README path: Compose Postgres, `make build`, migrate, `cairn demo`.

### Clean checkout, fake defaults, warm Docker/Go caches

Checkout: `/home/moji/Moji/cairn-audit-checkout` at `f24965d`, no `cairn.yaml`.  
Database: throwaway `pgvector/pgvector:pg16` on port 5434, because this machine already had the project volume on 5433.

| Step | Result | Time |
|---|---|---|
| `git clone` + build + migrate + ingest + cited ask | cited `payments-db.md` lines 9-20 | **3.11s** from clone to answer |
| `cairn demo` | healthy gate passed; degraded fingerprint gate failed as designed | **3.16s** from clone to demo end |

This is a warm-cache measurement. A cold `pgvector` pull was not repeated.

### Friction observed

1. **README assumes Go 1.27+ is already on `PATH`.** This machine keeps Go 1.27.5 in `~/.local/go1.27.5`. The README does not say how to install it.
2. **Compose project name is `deploy`.** The file is `deploy/docker-compose.yml`, so every checkout shares container `deploy-postgres-1` and volume `deploy_cairn-pg`.
3. **A leftover 768-d Ollama index breaks the default fake quickstart.** `migrate up` fails with `embedding dimension is 768 but config wants 384; run cairn reindex after changing cairn.yaml`. `reindex` then needs a second ingest. The README does not mention this.
4. **A gitignored `cairn.yaml` silently changes the quickstart.** With the local Ollama config, `cairn demo` used `qwen3:8b` and failed the healthy gate: `must_contain=0.875` vs demo pass `0.950`. README demo is written for fake providers.
5. **`git clone --local` into `/tmp` failed** with `Invalid cross-device link`. A normal `git clone` works. This is an audit-environment detail, not a README bug.
6. **`CAIRN_DATABASE_URL` overrides YAML.** Useful, but a leftover export can send commands at the wrong database. The first-run log should treat env as part of the operator contract.
7. **Ollama is optional and undocumented in the 60-second path.** That is correct for a no-key demo. The README should say the demo answers are extractive fake-chat output, not a production model.

Quick fixes landed: e2e no longer loads the developer's `cairn.yaml`; `cairn -c` works with `eval gate`. Remaining first-run items belong in W6 after approval.

## 6. Code review: 10 riskiest areas

| # | Area | Finding | Action |
|---|---|---|---|
| 1 | Config loading | CLI default `-c cairn.yaml` loads a developer file from cwd. E2E used repo root as cwd, so local Ollama config leaked into tests. | **Fixed:** e2e passes `--config` to a missing file. Makefile/`make eval` still honor `cairn.yaml`, which is reasonable for local runs and surprising for `make ci`. |
| 2 | CLI flags | `eval gate --config` shadowed the root `-c` shorthand. `cairn -c file eval gate ...` failed with `unknown shorthand flag: 'c'`. | **Fixed:** root command sets `TraverseChildren: true`. Rechecked: `-c` before `eval gate` works, and `eval gate --config eval/cairn.eval.yaml` still means the gate file. |
| 3 | Embedding dim / fingerprint | `EnsureDim` refuses a dim change while the volume still has the old dim. Error names `cairn reindex`, but reindex does not re-ingest by itself (`cairn reindex` clears chunks; the next ingest rebuilds). | Design: W6 `doctor` should print the exact sequence. |
| 4 | SQL | Search and writes are parameterized. Dim and `hnsw.ef_search` are interpolated with validated ints. FTS language is a bound `regconfig` parameter. | Keep. Add a test that a bogus `fts_language` fails closed. |
| 5 | SSRF / Git | HTTP(S) only; DNS checked at parse and dial; redirects rechecked. `gitclient.InstallProtocol` mutates a process-global client under a mutex. | Design: acceptable for v0.1; document that concurrent Git ingests serialize. |
| 6 | Path / symlink ingest | `..` is blocked. `follow_symlinks: true` can read outside the root via `os.ReadFile`. | Design: default stays skip. If follow is enabled, resolve and require the target to stay under root. |
| 7 | Prompt and citations | Sources are delimited. Citation parser accepts any `[n]` in range, including markers inside quoted source text if the model copies them. Fake chat cites one overlapping chunk, which caused the three must_contain misses. | W3/W4: measure citation correctness separately from hit@k. Consider stripping markers from source text. |
| 8 | must_contain matching | Needles are treated as regex when `regexp.Compile` succeeds, so `.` is a wildcard. The brief allows string/regex; the YAML looks like plain strings. | Document the regex behavior or require an explicit `re:` prefix. |
| 9 | HTTP auth and metrics | Auth compares hashed keys in constant time. Rate limiter is in-memory and per process. `/metrics` is open. Request metrics always label status `"200"`. | W8: record the real status code. Decide whether `/metrics` stays open. |
|10 | Concurrency / shutdown | API ingest uses `context.WithoutCancel` plus a 10-minute timeout. `serve` does not drain on SIGTERM. Provider goroutines close their token channel; no goleak check. | W6/W8: graceful shutdown and goleak in CI. |

Other bugs and gaps, not in the top 10:

- `CAIRN_EMBED_DIM` parse failure is ignored (`internal/config/config.go`).
- `obs` request log never includes document text; that part matches the brief.
- Replay cassette write errors are ignored (`_ = r.write`).
- Eval fingerprint omits git SHA, retrieval flags, and chunk overlap.
- Judge failures are silent: a judge error simply omits the metric.
- `ReplaceDocument` indexes `chunk.IndexText`, while displayed/cited text stays the body. That is intended after the retrieval fix.

No secret values were printed during this audit.

## 7. Competitive re-check

Checked 2026-12-20 against each project's current README (or the README path the repo root points to). Claims below are limited to what those READMEs actually say.

| Project | README date checked | What the README claims | Built-in CI eval gate for *this* RAG server? | Source |
|---|---|---|---|---|
| RAGFlow | 2026-12-20 | RAG + agent context engine, deep document parsing, citations, Docker, MCP plugin/skills, knowledge compilation, agentic retrieval | No | https://github.com/infiniflow/ragflow |
| Dify | 2026-12-20 | Visual workflows, agents, knowledge/RAG, chatflows, publish as app or API, Docker self-host | No | https://github.com/langgenius/dify |
| AnythingLLM | 2026-12-20 | Local chat with docs, agents, MCP, multi-user Docker features, many providers, telemetry on by default with opt-out | No | https://github.com/Mintplex-Labs/anything-llm |
| Onyx | 2026-12-20 | 50+ connectors, hybrid index, agentic RAG, MCP server, Docker/K8s/Helm, MIT CE | No | https://github.com/onyx-dot-app/onyx |
| R2R | 2026-12-20 | REST RAG, multimodal ingest, hybrid search + RRF, knowledge graphs, agentic RAG, citations | No | https://github.com/SciPhi-AI/R2R (`py/README.md`) |
| pgEdge RAG Server | 2026-12-20 | Go API over Postgres/pgvector, hybrid vector+BM25, SSE, several LLM providers | No | https://github.com/pgEdge/pgedge-rag-server |
| WeKnora | 2026-12-20 | RAG + agent + wiki, many doc sources, built-in MCP server, scoped API keys, Docker/K8s | No | https://github.com/Tencent/WeKnora |
| Ragas | 2026-12-20 | Python metrics and test-set generation for LLM apps | No CI gate in the README | https://github.com/vibrantlabsai/ragas |
| DeepEval | 2026-12-20 | Pytest-style LLM evals, `deepeval test run`, CI/CD integration claimed | Separate Python eval framework, not a RAG server | https://github.com/confident-ai/deepeval |
| promptfoo | 2026-12-20 | CLI/library for evals and red teaming, CI/CD docs, GitHub Action mentioned via site docs | Separate eval tool | https://github.com/promptfoo/promptfoo |
| TruLens | 2026-12-20 | OpenTelemetry tracing and judged RAG/agent metrics | No CI gate in the README | https://github.com/truera/trulens |
| raggate | 2026-12-20 | Thin pass/warn/fail CI gate, heuristic mode never blocks, one-line GitHub Action | Gate only; bring your own RAG target | https://github.com/abhay23-AI/raggate |

Verified correction to the original BUILD_BRIEF claim: "eval tools are separate Python libraries" is still true for Ragas, DeepEval, and TruLens. promptfoo is a CLI/library. **raggate is a CI gate**, so Cairn's remaining difference is the gate being inside the RAG server, with source-level expectations and record/replay, not the mere existence of a gate.

Cairn README currently says other RAG tools focus on connectors/agents/UI and that eval libraries sit beside the server. That remains directionally true. It does not mention raggate. The honest comparison table is intentionally not in the GitHub README.

Closest architecture peer on the README evidence: **pgEdge RAG Server** (Go + Postgres/pgvector + hybrid search + SSE). Closest eval-gate peer: **raggate**.

## 8. Latest results

There is no `docs/results/` directory and no committed campaign artifact. Failure categories from a real OTel or Celestia campaign are therefore unavailable.

Local live Ollama numbers from an earlier session on this machine (14 docs, 41 chunks, `nomic-embed-text` + `qwen3:8b`) are **not** published here, because they are not committed artifacts. They also used a gitignored cassette directory.

## 9. Quick fixes landed in the working tree

Not committed.

1. `e2e/e2e_test.go`: CLI invocations pass `--config` to a missing file so a developer `cairn.yaml` cannot switch e2e onto Ollama.
2. `cmd/cairn/main.go`: `TraverseChildren: true` so `cairn -c cairn.yaml eval gate ...` works.

Re-verified after the fixes: `make lint`, `make test`, and `make test-e2e` with `cairn.yaml` present.

## 10. Prioritized plan

Estimates are focused engineering days for one person who already knows this repo. They assume approval of this audit.

The improvement brief's default order is W1 then W2. The audit changes that order in two places:

- A thin **W6 first-run slice** should land before or beside W1, because a reused volume or local `cairn.yaml` currently breaks the README demo.
- **W3 should not start with retrieval experiments.** There is no campaign failure analysis yet. The first W3 milestone is a measured baseline campaign on the current retriever.

| Priority | Work | Why this order | Estimate | Depends on |
|---|---|---|---|---|
| P0 | Finish Phase 0 leftovers: README friction notes, `make ci` isolation guidance, regex/must_contain docs | Cheap, already measured | 0.5–1 d | approval |
| P0 | W6 slice: `cairn doctor` for DB/dim/provider, first-run error text, optional `make ci` that ignores local `cairn.yaml` | Unblocks every later demo | 2–3 d | approval |
| P0 | Baseline campaign on the current runbooks set, published under `docs/results/` from scripts | W3/W4 need failure categories | 2–4 d | golden-set reviewer |
| P0 | W1 `cairn capture` | Closes the incident-evidence gap without becoming a live observability product | 8–12 d | W6 slice recommended |
| P0 | W2 MCP + optional OpenAI-compat + key scopes | Adoption through tools people already use | 6–9 d | MCP spec/SDK pin |
| P0 | W3 retrieval experiments, one flag at a time | Only after baseline failures are known | 8–12 d | campaign + reviewer |
| P1 | W4 eval tooling | Makes later campaigns cheaper and more honest | 6–8 d | baseline artifacts |
| P1 | W5 bounded ingest (Go decls, YAML/JSON, gitignore) | Needed for a real repo trial | 4–6 d | |
| P1 | W6 remainder: init wizard, debug page, backup/upgrade docs | Operability | 4–6 d | |
| P1 | W7 measured performance | Needs named hardware | 4–6 d | hardware answer |
| P1 | W8 security hardening | Redaction reuse from W1, scopes from W2 | 4–6 d | W1, W2 |
| P1 | W9 distribution | After the first-run path is doctor-clean | 5–8 d | W6 |
| P2 | W10 Celestia trial | Needs W1 snapshots and preferably W5 Go ingest | 5–8 d | W1, W5, campaign rules |

If time is short: Phase 1 as the brief says (W1+W2), plus the W6 first-run slice, then stop for review.

### Risks

- Local Ollama eval can fail the demo `must_contain` bar even when retrieval hit@5 is 1.0. Publishing Ollama numbers needs repeated runs and a human-reviewed golden set.
- Fake-provider CI can stay green while live models miss exact strings. The gate must keep reporting both.
- Capture/redaction mistakes would index secrets. W1 needs the fuzz/corpus tests before any live snapshot is ingested.
- MCP and OpenAI-compat expand the auth surface. Scopes have to land with those endpoints.
- `make ci` on a dirty developer volume will keep failing until doctor/reindex guidance exists.
- Competitor READMEs move quickly. Re-verify again before any public comparison.

### Questions for approval

1. May `docs/AUDIT.md` be committed to GitHub, or should it stay in `local/` with the other review notes?
2. Should the published README keep the comparison table off GitHub, as previously requested?
3. For W2, which MCP clients must have verified recipes: Cursor, Claude Desktop, and/or another client you actually use?
4. Who reviews golden-set cases before they count in gates or published numbers?
5. What hardware should W7 name for benchmarks (this workstation, a cloud VM, or both)?
6. Is a thin W6 first-run slice (`doctor` + dim/reindex guidance) approved ahead of W1?
7. Should `make ci` ignore a local `cairn.yaml` so developer machines match GitHub CI?
8. For published quality numbers, is the default story fake-provider CI, live Ollama, or both with labels?
9. Is the OpenTelemetry Demo still the W1 live capture target, and is a frozen snapshot required for PR CI?
10. Do you still want W10 Celestia after W1, or should the second showcase wait until capture exists?

## 11. Stop

Phase 0 is complete. Waiting for approval before W1–W10 feature work.
