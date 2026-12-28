//go:build integration

package eval_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/eval"
	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestGateFailsOnDegradedRetrievers(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.URL = testdb.URL(t)
	a := openApp(t, ctx, cfg)
	root := repoRoot(t)
	if _, err := a.IngestPath(ctx, filepath.Join(root, "examples/runbooks")); err != nil {
		t.Fatal(err)
	}
	ds, err := eval.LoadDataset(filepath.Join(root, "eval/set.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	gate, err := eval.LoadGate(filepath.Join(root, "eval/cairn.eval.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	base, err := eval.Runner{App: a}.Execute(ctx, ds)
	if err != nil {
		t.Fatal(err)
	}
	code, report := eval.Evaluate(base, gate, nil)
	if code != eval.ExitPass {
		t.Fatalf("baseline should pass: %s metrics=%v", report, base.Metrics)
	}

	t.Run("shuffle", func(t *testing.T) {
		clone := *a
		clone.Cfg.Retrieve.Shuffle = true
		assertGateFails(t, ctx, &clone, ds, gate, base)
	})
	t.Run("starved-candidates", func(t *testing.T) {
		clone := *a
		clone.Cfg.Retrieve.TopK = 1
		clone.Cfg.Retrieve.CandidateK = 1
		clone.Cfg.Retrieve.HeadingRank = false
		clone.Cfg.Retrieve.Expand = false
		ds1 := ds
		ds1.Defaults.TopK = 1
		assertGateFails(t, ctx, &clone, ds1, gate, base)
	})
	t.Run("fts-disabled", func(t *testing.T) {
		clone := *a
		clone.Cfg.Retrieve.DisableFTS = true
		clone.Cfg.Retrieve.DisableVector = true
		assertGateFails(t, ctx, &clone, ds, gate, base)
	})
	t.Run("wrong-embedder", func(t *testing.T) {
		clone := *a
		clone.Embed = provider.FakeEmbedder{Dim: cfg.Embed.Dim, Model: "other-embed"}
		assertGateFails(t, ctx, &clone, ds, gate, base)
	})
	t.Run("tiny-chunks", func(t *testing.T) {
		cfg2 := cfg
		cfg2.Chunk.MaxTokens = 8
		cfg2.Chunk.Overlap = 0
		b, err := app.Open(ctx, cfg2)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(b.Close)
		if err := b.Reindex(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := b.IngestPath(ctx, filepath.Join(root, "examples/runbooks")); err != nil {
			t.Fatal(err)
		}
		assertGateFails(t, ctx, b, ds, gate, base)
	})
}

func assertGateFails(t *testing.T, ctx context.Context, a *app.App, ds eval.Dataset, gate eval.GateConfig, base eval.Run) {
	t.Helper()
	run, err := eval.Runner{App: a}.Execute(ctx, ds)
	if err != nil {
		t.Fatal(err)
	}
	code, report := eval.Evaluate(run, gate, &base)
	if code == eval.ExitPass {
		t.Fatalf("degraded retriever unexpectedly passed: %s metrics=%v", report, run.Metrics)
	}
}

func openApp(t *testing.T, ctx context.Context, cfg config.Config) *app.App {
	t.Helper()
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
