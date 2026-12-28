# Ingest

Cairn indexes local directories and Git URLs. Include/exclude globs, `.gitignore`, binary detection, and `max_file_bytes` bound the walk.

## Formats

| Extension | Chunking |
|---|---|
| `.md` | Heading sections, tables kept together when possible |
| `.txt` | Line windows |
| `.html` `.htm` | Visible text |
| `.pdf` | Text PDFs, cited by page |
| `.go` | Declarations with doc comments, package, and line ranges |
| `.yaml` `.yml` `.json` | Top-level keys; OpenAPI/Swagger by operation |
| `.toml` | Tables and preamble |
| `.rst` `.adoc` `.asciidoc` | Heading detection, then line windows |
| other source | Line windows if the include glob allows the file |

Unsupported binary files are marked failed and counted in `binary=`. Document unsupported formats by leaving them out of `ingest.include`.

## Defaults

Default includes cover the table above. `.git`, `node_modules`, `.agents`, `.claude`, `.cursor`, `cairn.yaml`, and `.env` files stay excluded. `ingest.respect_gitignore` defaults to true. `ingest.secrets_mode` defaults to `redact`; `skip` and `fail` are also valid. PDF text is scanned after extraction. HTTP directory sources must stay inside `ingest.allowed_roots`.

Re-ingest is idempotent: unchanged content hashes skip work. `chunk.IndexVersion` is `7` and is mixed into the hash, so a chunker change reindexes on the next ingest. Markdown headings keep code-span text, so `` #### `GasPerBlobByte` `` anchors as `gasperblobbyte`. A single line longer than `chunk.max_tokens` is split so embedding models with a small context window can index it. Each chunk is indexed with identifiers from its own body, including the split parts of dotted names such as `gov.MinDeposit`. The first chunk of a heading also carries a short alias line of identifiers, filenames, and code-span terms from that section. Hex digests stay out of that alias line, and the line is capped so embedding models with a small context window can index it.

```bash
cairn ingest ./docs
```

The CLI prints indexed, skipped, failed, deleted, ignored, binary, and per-extension counts.

## Pipeline

Ingest walks files, honors include/exclude globs and `.gitignore`, skips unchanged hashes, scans for secrets, chunks, embeds path plus heading plus body plus identifier aliases, and replaces chunks in one transaction.

```mermaid
flowchart TB
  Target["cairn ingest path or http/https Git URL, or POST /v1/sources/id/ingest"] --> Kind{"Git URL?"}
  Kind -->|yes| Guard["ssrf.Guard: DNS, private/loopback/metadata block, redirect re-check"]
  Guard --> Clone["shallow clone with go-git"]
  Kind -->|no| Local["absolute local path; file targets use the parent dir"]
  Clone --> Walk
  Local --> Walk["WalkDir"]
  Walk --> Skip["skip .git, node_modules, optional .gitignore, include/exclude globs, unfollowed symlinks"]
  Skip --> File["read file"]
  File --> Bounds["fail if over max_file_bytes"]
  Bounds --> Binary{"PDF or text?"}
  Binary -->|binary| FailBin["mark failed, count binary"]
  Binary -->|text| Secrets["capture.Redact via ingest.secrets_mode: redact, skip, or fail"]
  Binary -->|PDF| Extract["extract text, then scan secrets"]
  Secrets --> Hash["sha256 of IndexVersion + body"]
  Extract --> Hash
  Hash --> Same{"same hash and status indexed?"}
  Same -->|yes| SkipDoc["skip"]
  Same -->|no| Split["chunk.Split by extension"]
  Split --> IndexText["embed path + heading trail + body"]
  IndexText --> Embed["batched embed, 16 texts, 4 workers"]
  Embed --> Tx["ReplaceDocument: document row, chunks, HNSW vector, FTS tsv"]
  Tx --> Missing["DeleteMissing paths no longer in the walk"]
  Missing --> Audit["audit_events ingest actor/action/target"]
```

API ingest is asynchronous: the handler returns `202` with a `run_id`, then a bounded worker (`server.max_concurrent_ingests`) runs the same pipeline. Unchanged files skip work. A chunker change bumps `chunk.IndexVersion` (`7` today), so the next ingest rewrites documents. If embedding fails for one file, that document is marked `failed` and the walk continues.
