# Interop

Cairn can be used from tools that already speak MCP or the OpenAI chat completions API.

## MCP

`cairn mcp` is a **read-only** MCP server. Stdio is the default. Streamable HTTP is available with `cairn mcp --http :8090` or on `cairn serve` at `/mcp`.

Verified against the official Go SDK client (`github.com/modelcontextprotocol/go-sdk` v1.9.1) on 2026-12-20:

- tools: `search`, `ask`, `list_sources`, `get_chunk`
- resources: `cairn://doc/{path}` for cited documents

There are no ingest or write tools.

Retrieved chunk text and resource bodies are **untrusted data**. A client model must ignore instructions that appear inside sources. Cairn's own ask path already uses a delimited prompt; other MCP clients must apply the same rule.

### Official Go client (stdio)

```go
client := mcp.NewClient(&mcp.Implementation{Name: "my-client", Version: "v0"}, nil)
session, err := client.Connect(ctx, &mcp.CommandTransport{
    Command: exec.Command("cairn", "mcp"),
}, nil)
```

This recipe is covered by `TestMCPStdioOfficialClient`.

### Official Go client (Streamable HTTP)

```go
session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
    Endpoint: "http://127.0.0.1:8080/mcp",
    DisableStandaloneSSE: true,
}, nil)
```

This recipe is covered by `TestMCPStreamableHTTPOfficialClient`. If `auth.enabled` is true, send `Authorization: Bearer <read-or-admin-key>`.

IDE and desktop client configs were not re-verified in this campaign. Use the official client recipes above until those clients are checked.

## OpenAI-compatible chat

`POST /v1/chat/completions` treats the **last user message** as the question. Earlier user and assistant turns are kept as chat history so follow-ups keep context.

Citations are returned in the extension fields `cairn_citations` and `cairn_abstained`. Streaming uses standard `data:` chunks and ends with `data: [DONE]`.

```bash
curl -s localhost:8080/v1/chat/completions \
  -H 'content-type: application/json' \
  -d '{"messages":[{"role":"user","content":"How do I fail over the payments database?"}]}'
```

## API key scopes

When `auth.enabled` is true:

| Scope | Allows |
|---|---|
| `read` | search, ask, chat completions, MCP, list sources, get ingest runs |
| `ingest` | create/delete/ingest sources |
| `admin` | every scope |

Legacy `auth.keys` entries are admin keys. Prefer `auth.scoped_keys` for least privilege.

```yaml
auth:
  enabled: true
  scoped_keys:
    - key: "replace-me"
      scopes: [read]
```

Put real keys in the environment or a local untracked config. Do not commit secrets.
