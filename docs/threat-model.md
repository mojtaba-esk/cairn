# Threat model (STRIDE-lite)

| Threat | Example | Mitigation |
|---|---|---|
| Spoofing | Stolen API key | Hashed keys, TLS at the edge, rotate keys and drop old config hashes on restart |
| Tampering | Poisoned runbook | Git history, ingest hashes, citations show the source |
| Repudiation | Denied admin action | `audit_events` records actor, action, and target. Request IDs and ingest run records also exist |
| Information disclosure | Prompt injection exfiltrates other docs | Delimited sources; still not solved. See [prompt-injection](prompt-injection.md) |
| Information disclosure | Credentials indexed from docs | Ingest secret scan reuses W1 redaction (`ingest.secrets_mode`: redact, skip, or fail) |
| Information disclosure | Citations leak sensitive paths | Operators choose the corpus |
| Information disclosure | HTTP ingest reads host files | Directory sources over HTTP stay inside `ingest.allowed_roots`; CLI ingest remains an operator action |
| Information disclosure | Logs contain document text or keys | Request logs record method, path, and duration only |
| Denial of service | Huge PDF or ingest flood | Size limits, body limits, max concurrent ingests, per-key rate limits |
| Elevation | SSRF to metadata IP | DNS resolve, block private ranges, re-check redirects |
| Supply chain | Compromised CI action or unreproducible binary | Actions pinned by SHA; govulncheck, gitleaks, image scan, SBOM, signed checksums, `scripts/repro-build.sh` |
