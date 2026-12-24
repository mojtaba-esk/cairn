# ADR 0005: Documentation site

- **Status:** Deferred
- **Date:** 2026-12-20
- **Updated:** 2026-12-24

## Context

The brief says “MkDocs Material or equivalent; decide in an ADR.” Checked on 2026-12-20:

- Material for MkDocs is in maintenance mode and **EOL on 2027-05-05**. Its own site directs new work to Zensical.
- Zensical is the Material successor, still 0.x (0.1.6).
- Upstream MkDocs 1.x last released 1.6.1 in 2024.
- Astro Starlight is actively maintained (`@astrojs/starlight` 0.43.3, 2026-12-11), Markdown-first, built-in search.

Starting a new docs site on Material would create a migration during Cairn’s first year.

## Decision

Public documentation is Markdown in `docs/`. README links to those files. A generated HTML docs site can be added later. If that happens, Astro Starlight remains the preferred generator, with Zensical as the fallback.

## Consequences

- Building or running Cairn does not need Node.js.
- Contributors read and edit `docs/*.md` in the repository.
- A hosted docs URL is later work. See `docs/ROADMAP.md`.
