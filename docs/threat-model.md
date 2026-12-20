# Threat model (STRIDE-lite)

| Threat | Example | Mitigation |
|---|---|---|
| Spoofing | Stolen API key | Hashed keys, TLS at the edge, rotate keys |
| Tampering | Poisoned runbook | Git history, ingest hashes, citations show the source |
| Repudiation | Denied admin action | Request IDs and ingest run records |
| Information disclosure | Prompt injection exfiltrates other docs | Delimited sources; still not solved |
| Information disclosure | Citations leak sensitive paths | Operators choose the corpus |
| Denial of service | Huge PDF or ingest flood | Size limits, body limits, max concurrent ingests |
| Elevation | SSRF to metadata IP | DNS resolve, block private ranges, re-check redirects |
