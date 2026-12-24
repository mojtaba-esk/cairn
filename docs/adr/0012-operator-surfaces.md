# ADR 0012: Operator surfaces

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Operators asked for a browser UI and an interactive terminal console in addition to the existing one-shot CLI. The brief prefers the standard library and no web framework.

## Decision

Keep `cairn ingest` and `cairn ask` as the default. Add `cairn console` as a stdlib `bufio` prompt in `internal/console`. Serve the browser UI from the existing `net/http` server as embedded HTML/CSS/JS at `/ui`. The page is a local chat surface: Enter asks, the top bar selects chat provider and model, follow-up questions keep the current chat history, New chat starts over, Stop or Escape cancels, answers render as markdown, citations stay visible, and `POST /v1/ask` streaming reports searching and writing status. Enable that page with `cairn web`, `cairn serve --ui`, or `server.ui_enabled`. Do not add a TUI toolkit or a JavaScript framework.

## Consequences

- No new module dependency.
- The HTML page calls the existing `/v1` API. Auth still applies to those API routes.
- `GET /ui` is the static shell so a browser can load the token field. `/ui/last-eval` stays a read-scoped API.
