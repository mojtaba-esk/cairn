# ADR 0010: Git clone implementation

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

Remote Git ingest by URL is in scope, with SSRF protections. The production image is distroless, so it cannot assume a `git` binary. Options: shell out to `git`, or use go-git.

Checked on 2026-12-20: go-git v5.19.5 is the latest stable line. v6 is still beta (`v6.0.0-beta.2`).

## Decision

Clone with **go-git v5** (pure Go). After clone, ingest the working tree with the same directory walker, globs, and path-traversal rules as local ingest. SSRF checks run on the resolved URL before clone and on redirects.

## Consequences

- Distroless image stays git-free.
- go-git protocol coverage is slightly narrower than the git CLI; docs list supported URL schemes (`https` only in v0.1).
- Revisit go-git v6 when it has a stable release.
