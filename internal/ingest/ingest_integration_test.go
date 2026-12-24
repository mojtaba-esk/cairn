//go:build integration

package ingest_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestIngestGoYAMLGitignoreIdempotent(t *testing.T) {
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
	mustWrite := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(".gitignore", "secret.md\n")
	mustWrite("secret.md", "# Secret\n\ndo not index me\n")
	mustWrite("promote.go", "package db\n\n// Promote runs pg_promote on the replica.\nfunc Promote() string { return \"pg_promote\" }\n")
	mustWrite("app.yaml", "database:\n  host: pay-db-1\n")
	mustWrite("cairn.yaml", "database:\n  host: secret-db\n")
	mustWrite("blob.md", string([]byte{'#', ' ', 'x', 0, 'y'}))

	first, err := a.IngestPath(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if first.Indexed < 2 {
		t.Fatalf("indexed %+v", first)
	}
	cfgHits, err := a.Search(ctx, "secret-db")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range cfgHits {
		if h.Path == "cairn.yaml" {
			t.Fatal("cairn.yaml was indexed")
		}
	}
	if first.Ignored == 0 {
		t.Fatalf("expected gitignore skip, got %+v", first)
	}
	if first.Binary == 0 {
		t.Fatalf("expected binary skip, got %+v", first)
	}

	ask, err := a.Ask(ctx, "What does Promote run on the replica?")
	if err != nil {
		t.Fatal(err)
	}
	if ask.Abstained {
		t.Fatalf("expected go source hit, got %+v", ask)
	}

	secret, err := a.Ask(ctx, "do not index me")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range secret.Hits {
		if h.Path == "secret.md" {
			t.Fatal("gitignored file was indexed")
		}
	}

	second, err := a.IngestPath(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if second.Skipped < 2 || second.Indexed != 0 {
		t.Fatalf("idempotent reingest %+v", second)
	}

	if err := os.WriteFile(filepath.Join(dir, "promote.go"), []byte("package db\n\n// Promote runs pg_promote twice.\nfunc Promote() string { return \"pg_promote\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	third, err := a.IngestPath(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if third.Indexed != 1 {
		t.Fatalf("incremental ingest should rewrite only the changed file: %+v", third)
	}
	if third.Skipped < 1 {
		t.Fatalf("unchanged files should skip: %+v", third)
	}
}
