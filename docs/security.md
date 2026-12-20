# Security

- API keys are hashed with SHA-256 and compared in constant time. Plaintext keys are not logged.
- Config dumps use `Redacted()`.
- Local ingest rejects `..` path traversal. Symlinks are skipped unless `ingest.follow_symlinks` is true.
- Remote Git ingest resolves DNS, blocks private, loopback, link-local, and metadata addresses, and re-checks redirects.
- Archives are not supported.
- Retrieved text is passed to the model as delimited quoted sources. The system prompt tells the model to ignore instructions inside sources. This reduces prompt-injection risk. It does not eliminate it.

Container images are distroless and non-root. The Compose service uses a read-only root filesystem.
