# ADR 0005: Documentation site

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The brief says “MkDocs Material or equivalent; decide in an ADR.” Checked on 2026-12-20:

- Material for MkDocs is in maintenance mode and **EOL on 2027-05-05**. Its own site directs new work to Zensical.
- Zensical is the Material successor, still 0.x (0.1.6).
- Upstream MkDocs 1.x last released 1.6.1 in 2024.
- Astro Starlight is actively maintained (`@astrojs/starlight` 0.43.3, 2026-12-11), Markdown-first, built-in search.

Starting a new docs site on Material would create a migration during Cairn’s first year.

## Decision

Build the docs site with **Astro Starlight**. Source Markdown stays in `docs/`. Config/CLI reference pages are generated into the site so they cannot drift. API reference is rendered from `api/openapi.yaml`.

## Consequences

- Docs builds need Node.js in the `make docs` target and in the docs CI job. The Go binary and server runtime do not.
- If Starlight is rejected, the fallback is Zensical, accepting 0.x risk, not Material.
