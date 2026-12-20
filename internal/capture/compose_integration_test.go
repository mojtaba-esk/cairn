//go:build integration

package capture

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCaptureComposeStack(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("docker is required for the compose capture integration test")
	}
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join("testdata", "compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	compose := filepath.Join(dir, "compose.yml")
	if err := os.WriteFile(compose, src, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	up := exec.CommandContext(ctx, "docker", "compose", "-p", "cairn-capture-it", "-f", compose, "up", "-d")
	if out, err := up.CombinedOutput(); err != nil {
		t.Fatalf("compose up: %v %s", err, out)
	}
	t.Cleanup(func() {
		down := exec.Command("docker", "compose", "-p", "cairn-capture-it", "-f", compose, "down", "-v", "--remove-orphans")
		_ = down.Run()
	})
	deadline := time.Now().Add(30 * time.Second)
	var logs []byte
	for time.Now().Before(deadline) {
		logs, err = exec.CommandContext(ctx, "docker", "compose", "-p", "cairn-capture-it", "-f", compose, "logs", "--no-color").CombinedOutput()
		if err == nil && strings.Contains(string(logs), "checkout timeout") {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !strings.Contains(string(logs), "checkout timeout") {
		t.Fatalf("compose logs missing incident line: %s", logs)
	}
	since := time.Now().UTC().Add(-10 * time.Minute)
	until := time.Now().UTC().Add(time.Minute)
	col := Collector{}
	lines, _, err := col.Collect(ctx, Request{
		Since:          since,
		Until:          until,
		ComposeFile:    compose,
		ComposeProject: "cairn-capture-it",
	})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := Build(BuildOptions{
		Meta:     Meta{System: "compose-it", Symptom: "checkout timeouts", Tool: "cairn-test", CapturedAt: time.Now().UTC()},
		Lines:    lines,
		MaxBytes: 16 << 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(snap.Markdown, "supersecretvalue") {
		t.Fatal("secret leaked from compose logs")
	}
	if !strings.Contains(snap.Markdown, "checkout timeout") {
		t.Fatalf("snapshot missing incident evidence: %s", snap.Markdown)
	}
}
