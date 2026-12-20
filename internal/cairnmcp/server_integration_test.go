//go:build integration

package cairnmcp_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/mojtaba-esk/cairn/internal/api"
	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/cairnmcp"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/obs"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestMCPOfficialClientToolsAndResource(t *testing.T) {
	ctx := context.Background()
	a := openIndexed(t)
	srv := cairnmcp.New(a)
	client := mcp.NewClient(&mcp.Implementation{Name: "cairn-test", Version: "v0"}, nil)
	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := srv.MCP().Connect(ctx, t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"search", "ask", "list_sources", "get_chunk"} {
		if !names[want] {
			t.Fatalf("missing tool %s in %v", want, names)
		}
	}
	ask, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "ask", Arguments: map[string]any{"question": "How do I fail over the payments database?"}})
	if err != nil {
		t.Fatal(err)
	}
	if ask.IsError {
		t.Fatalf("ask error: %+v", ask)
	}
	text := toolText(ask)
	if !strings.Contains(text, "promote the replica") {
		t.Fatalf("ask text: %s", text)
	}
	search, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "search", Arguments: map[string]any{"query": "payments failover"}})
	if err != nil {
		t.Fatal(err)
	}
	if search.IsError {
		t.Fatalf("search error: %+v", search)
	}
	res, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: cairnmcp.DocURI("payments-db.md")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Contents) == 0 || !strings.Contains(res.Contents[0].Text, "promote the replica") {
		t.Fatalf("resource: %+v", res.Contents)
	}
}

func TestMCPStreamableHTTPOfficialClient(t *testing.T) {
	ctx := context.Background()
	a := openIndexed(t)
	apiSrv := api.New(a, obs.Logger(false, "error"), obs.NewMetrics(prometheus.NewRegistry()))
	ts := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(ts.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "cairn-http-test", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             ts.URL + "/mcp",
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	ask, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "ask", Arguments: map[string]any{"question": "How do I fail over the payments database?"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolText(ask), "promote the replica") {
		t.Fatalf("http ask: %s", toolText(ask))
	}
}

func TestMCPStdioOfficialClient(t *testing.T) {
	ctx := context.Background()
	url := testdb.URL(t)
	root := repoRoot(t)
	bin := filepath.Join(t.TempDir(), "cairn")
	build := exec.Command("go", "build", "-o", bin, "./cmd/cairn")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	cfg := filepath.Join(t.TempDir(), "missing.yaml")
	env := append(os.Environ(), "CAIRN_DATABASE_URL="+url)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"--config", cfg}, args...)...)
		cmd.Dir = root
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	run("migrate", "up")
	run("ingest", "examples/runbooks")
	mcpCmd := exec.Command(bin, "--config", cfg, "mcp")
	mcpCmd.Dir = root
	mcpCmd.Env = env
	client := mcp.NewClient(&mcp.Implementation{Name: "cairn-stdio-test", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, &mcp.CommandTransport{Command: mcpCmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	ask, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "ask", Arguments: map[string]any{"question": "How do I fail over the payments database?"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolText(ask), "promote the replica") {
		t.Fatalf("stdio ask: %s", toolText(ask))
	}
}

func openIndexed(t *testing.T) *app.App {
	t.Helper()
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.URL = testdb.URL(t)
	a, err := app.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	if err := a.Store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.EnsureDim(ctx, cfg.Embed.Dim); err != nil {
		t.Fatal(err)
	}
	root := repoRoot(t)
	if _, err := a.IngestPath(ctx, filepath.Join(root, "examples/runbooks")); err != nil {
		t.Fatal(err)
	}
	return a
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "../.."))
}

func toolText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	if b.Len() == 0 && res.StructuredContent != nil {
		return strings.TrimSpace(strings.ReplaceAll(stringify(res.StructuredContent), "\n", " "))
	}
	return b.String()
}

func stringify(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
