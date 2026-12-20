# ADR 0011: MCP server SDK

## Status

Accepted 2026-12-20.

## Context

W2 requires a read-only MCP server over stdio and Streamable HTTP. The improvement brief requires verifying the current spec and official SDK before adding a dependency.

Checked on 2026-12-20:

- Official SDK: `github.com/modelcontextprotocol/go-sdk`
- Latest module version: `v1.9.1`
- SDK v1.7.0+ implements MCP spec `2026-07-28` and earlier supported versions
- README examples cover stdio servers and clients; Streamable HTTP uses `mcp.NewStreamableHTTPHandler`

## Decision

Pin `github.com/modelcontextprotocol/go-sdk v1.9.1`. Use the official client in contract tests. Kubernetes capture continues to shell out to `kubectl`; MCP does not add a second protocol stack.

## Consequences

Cairn gains one justified dependency. MCP tools stay read-only. Retrieved document text returned through MCP is untrusted data.
