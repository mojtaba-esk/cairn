//go:build integration

package ingest_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestIngestRedactsSecretsByDefault(t *testing.T) {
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
	dir := t.TempDir()
	secret := "api_key=supersecretvalue99"
	if err := os.WriteFile(filepath.Join(dir, "leak.md"), []byte("# Leak\n\n"+secret+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.IngestPath(ctx, dir); err != nil {
		t.Fatal(err)
	}
	text, err := a.Store.DocumentText(ctx, "leak.md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "supersecretvalue99") {
		t.Fatalf("indexed secret: %q", text)
	}
	if !strings.Contains(text, "[REDACTED_SECRET]") {
		t.Fatalf("expected redaction marker, got %q", text)
	}
	events, err := a.Store.ListAudit(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 || events[0].Action != "ingest" {
		t.Fatalf("audit %+v", events)
	}
	for _, e := range events {
		if strings.Contains(e.Target, "supersecretvalue99") || strings.Contains(e.Actor, "supersecretvalue99") {
			t.Fatalf("audit leaked secret: %+v", e)
		}
	}
}

func TestIngestSecretsFailMode(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.URL = testdb.URL(t)
	cfg.Ingest.SecretsMode = "fail"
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
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "leak.md"), []byte("api_key=supersecretvalue99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = a.IngestPath(ctx, dir)
	if err == nil || !strings.Contains(err.Error(), "secrets detected") {
		t.Fatalf("expected fail, got %v", err)
	}
	if strings.Contains(err.Error(), "supersecretvalue99") {
		t.Fatal("error included secret value")
	}
}
