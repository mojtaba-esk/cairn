//go:build e2e

package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestSnapshotAskThroughMCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ctr, err := postgres.Run(ctx,
		"pgvector/pgvector:pg16",
		postgres.WithDatabase("cairn"),
		postgres.WithUsername("cairn"),
		postgres.WithPassword("cairn"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctr.Terminate(context.Background()) })
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	root := repoRoot(t)
	bin := filepath.Join(t.TempDir(), "cairn")
	build := exec.Command("go", "build", "-o", bin, "./cmd/cairn")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	env := append(os.Environ(), "CAIRN_DATABASE_URL="+url)
	cfg := filepath.Join(t.TempDir(), "missing-cairn.yaml")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, append([]string{"--config", cfg}, args...)...)
		cmd.Dir = root
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	logPath := filepath.Join(t.TempDir(), "checkout.log")
	if err := os.WriteFile(logPath, []byte("2026-12-20T11:41:02Z checkout timeout waiting for payments charge\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snapDir := t.TempDir()
	snap := filepath.Join(snapDir, "checkout.md")
	run("capture", "--system", "otel-demo", "--symptom", "checkout timeouts",
		"--since", "2026-12-20T11:00:00Z", "--until", "2026-12-20T12:00:00Z",
		"--log-file", logPath, "--out", snap)
	run("migrate", "up")
	run("ingest", snapDir)

	mcpCmd := exec.Command(bin, "--config", cfg, "mcp")
	mcpCmd.Dir = root
	mcpCmd.Env = env
	client := mcp.NewClient(&mcp.Implementation{Name: "cairn-e2e", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, &mcp.CommandTransport{Command: mcpCmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	ask, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "ask",
		Arguments: map[string]any{"question": "Why did checkout requests time out?"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, c := range ask.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	got := text.String()
	if !strings.Contains(got, "payments") && !strings.Contains(got, "checkout") {
		t.Fatalf("mcp ask: %s", got)
	}
}
