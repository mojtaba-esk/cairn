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

func TestFrozenSnapshotCaptureAsk(t *testing.T) {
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
	if err := os.WriteFile(logPath, []byte("2026-12-20T11:41:02Z checkout timeout waiting for payments charge api_key=supersecretvalue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snapDir := t.TempDir()
	snap := filepath.Join(snapDir, "checkout.md")
	out := run("capture", "--system", "otel-demo", "--symptom", "checkout timeouts",
		"--since", "2026-12-20T11:00:00Z", "--until", "2026-12-20T12:00:00Z",
		"--log-file", logPath, "--out", snap)
	if !bytes.Contains([]byte(out), []byte("redactions=")) {
		t.Fatalf("capture output: %s", out)
	}
	body, err := os.ReadFile(snap)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("supersecretvalue")) {
		t.Fatal("secret written to snapshot")
	}
	run("migrate", "up")
	run("ingest", snapDir)
	ask := run("ask", "Why did checkout requests time out?")
	if !bytes.Contains([]byte(ask), []byte("payments")) && !bytes.Contains([]byte(ask), []byte("checkout")) {
		t.Fatalf("ask: %s", ask)
	}
	frozen := run("ingest", "examples/snapshots")
	_ = frozen
	runJSON := filepath.Join(t.TempDir(), "incident.json")
	run("eval", "run", "-f", "eval/incident.yaml", "--mode", "live", "-o", runJSON)
	run("eval", "gate", runJSON, "--config", "eval/incident.eval.yaml")
}
