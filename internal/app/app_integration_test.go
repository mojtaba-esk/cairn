//go:build integration

package app_test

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

func TestIngestAskAbstainAndCorruptPDF(t *testing.T) {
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
	res, err := a.IngestPath(ctx, filepath.Join(root, "examples/runbooks"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Indexed == 0 {
		t.Fatalf("indexed nothing: %+v", res)
	}
	again, err := a.IngestPath(ctx, filepath.Join(root, "examples/runbooks"))
	if err != nil {
		t.Fatal(err)
	}
	if again.Skipped == 0 {
		t.Fatalf("expected idempotent skip, got %+v", again)
	}
	ask, err := a.Ask(ctx, "How do I fail over the payments database?")
	if err != nil {
		t.Fatal(err)
	}
	if ask.Abstained {
		t.Fatal("expected an answer")
	}
	if !strings.Contains(ask.Answer, "promote the replica") {
		t.Fatalf("answer %q", ask.Answer)
	}
	if len(ask.Citations) == 0 {
		t.Fatal("expected citations")
	}
	unknown, err := a.Ask(ctx, "What is our enterprise pricing?")
	if err != nil {
		t.Fatal(err)
	}
	if !unknown.Abstained {
		t.Fatalf("expected abstain, got %q", unknown.Answer)
	}

	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "broken.pdf"), []byte("%PDF-not-a-real-pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "ok.md"), []byte("# Ok\n\nkeep indexing this file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := a.IngestPath(ctx, bad)
	if err != nil {
		t.Fatal(err)
	}
	if got.Failed == 0 {
		t.Fatalf("expected corrupt pdf failure, got %+v", got)
	}
	if got.Indexed == 0 {
		t.Fatalf("other files should continue, got %+v", got)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "../.."))
}
