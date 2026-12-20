//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestCLIIngestAskEvalGate(t *testing.T) {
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
	// Ignore a developer's gitignored cairn.yaml so e2e stays on fake providers.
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
	run("migrate", "up")
	run("ingest", "examples/runbooks")
	out := run("ask", "How do I fail over the payments database?")
	if !bytes.Contains([]byte(out), []byte("promote the replica")) {
		t.Fatalf("ask output: %s", out)
	}
	if bytes.Contains([]byte(out), []byte("Kafka")) {
		t.Fatalf("answer dumped unrelated sources: %s", out)
	}
	unknown := run("ask", "What is our enterprise pricing?")
	if !bytes.Contains([]byte(unknown), []byte("I don't know based on the indexed sources.")) {
		t.Fatalf("expected abstain, got %s", unknown)
	}
	runJSON := filepath.Join(t.TempDir(), "run.json")
	run("eval", "run", "-f", "eval/demo.yaml", "--mode", "live", "-o", runJSON)
	run("eval", "gate", runJSON, "--config", "eval/demo.eval.yaml")
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, ".."))
}
