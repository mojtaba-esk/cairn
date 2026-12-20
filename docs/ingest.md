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

Default includes cover the table above. `.git` and `node_modules` stay excluded. `ingest.respect_gitignore` defaults to true. `ingest.secrets_mode` defaults to `redact`; `skip` and `fail` are also valid. PDF text is scanned after extraction.

Re-ingest is idempotent: unchanged content hashes skip work. `chunk.IndexVersion` is `3` and is mixed into the hash, so a chunker change reindexes on the next ingest.

```bash
cairn ingest ./docs
```

The CLI prints indexed, skipped, failed, deleted, ignored, binary, and per-extension counts.
