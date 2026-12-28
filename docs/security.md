# Security

- API keys are hashed with SHA-256 and compared in constant time. Plaintext keys are not logged.
- Config dumps use `Redacted()`, including the database URL password.
- Local CLI and console ingest can use an operator-supplied path. HTTP `POST /v1/sources` with `kind=dir` only accepts paths inside `ingest.allowed_roots` (default: the process working directory). Git sources must be `http` or `https` and pass the SSRF guard at create time.
- Local ingest rejects `..` path traversal. Symlinks are skipped unless `ingest.follow_symlinks` is true. Followed symlink targets must stay inside the ingest root.
- Remote Git ingest resolves DNS, blocks private, loopback, link-local, and metadata addresses, ignores `HTTP_PROXY`/`HTTPS_PROXY`, and re-checks redirects.
- Archives are not supported.
- Retrieved text is passed to the model as delimited quoted sources. The system prompt tells the model to ignore instructions inside sources. This reduces prompt-injection risk. It does not eliminate it. See [prompt-injection](prompt-injection.md).
- MCP tool results and cited-document resources return the same untrusted source text. Clients must treat that text as data.
- API keys can be scoped to `read`, `ingest`, or `admin`. Legacy unscoped keys remain admin for compatibility.
- Ingest scans non-binary files with the capture redactor. `ingest.secrets_mode` is `redact` (default), `skip`, or `fail`. PDF text is scanned after extraction. Error messages do not include secret values.
- Ingest, source create/delete, and reindex write `audit_events` with actor, action, and target only. `cairn audit` prints recent rows.
- Request logs do not include bodies, document text, or API keys.

## Key rotation

1. Add the new key to `auth.keys` or `auth.scoped_keys` (or `CAIRN_AUTH_KEYS`).
2. Restart `cairn serve`. Startup replaces stored `config-*` and `scoped-*` hashes with the current config set.
3. Move clients to the new key.
4. Remove the old key from config and restart again.
5. Confirm the old key returns 401.

## Supply chain

GitHub PR CI runs `govulncheck`, a gitleaks secret scan, a Trivy image scan, a docs build, and `scripts/repro-build.sh`. Local `make ci` runs fmt, lint, unit coverage, integration, e2e, eval, and `govulncheck`. Release builds publish an SBOM and sign `checksums.txt` with cosign. GitHub Actions are pinned by commit SHA.

Container images are distroless and non-root. The Compose service uses a read-only root filesystem.
