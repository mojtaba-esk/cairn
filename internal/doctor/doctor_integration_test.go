//go:build integration

package doctor

import (
	"context"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestDoctorPassesOnMigratedFakeStack(t *testing.T) {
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
	rep := Run(ctx, cfg)
	if rep.Failed() {
		t.Fatalf("doctor failed: %s", Format(rep))
	}
}

func TestDoctorFailsOnDimMismatch(t *testing.T) {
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
	if err := a.Store.EnsureDim(ctx, 384); err != nil {
		t.Fatal(err)
	}
	cfg.Embed.Dim = 768
	rep := Run(ctx, cfg)
	if !rep.Failed() {
		t.Fatal("expected dim mismatch failure")
	}
}
