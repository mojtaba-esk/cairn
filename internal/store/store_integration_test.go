//go:build integration

package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/mojtaba-esk/cairn/internal/store"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestMigrateSearchAndIdempotentReplace(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureDim(ctx, 4); err != nil {
		t.Fatal(err)
	}
	src, err := st.UpsertSource(ctx, "dir", "/tmp/runbooks", "fake|fake-embed|4")
	if err != nil {
		t.Fatal(err)
	}
	doc := store.Document{ID: uuid.New(), SourceID: src.ID, Path: "payments-db.md", ContentHash: "abc", Status: "indexed"}
	chunks := []store.Chunk{{
		ID: uuid.New(), Ordinal: 0, Text: "promote the replica with pg_promote",
		HeadingTrail: []string{"Failover"}, HeadingAnchor: "failover",
		StartLine: 1, EndLine: 2, TokenCount: 8,
		Embedding: []float32{1, 0, 0, 0}, EmbeddingFingerprint: "fake|fake-embed|4",
	}}
	if err := st.ReplaceDocument(ctx, doc, chunks, "simple"); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceDocument(ctx, doc, chunks, "simple"); err != nil {
		t.Fatal(err)
	}
	hits, err := st.SearchVector(ctx, []float32{1, 0, 0, 0}, "fake|fake-embed|4", 5, 40)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("vector hits %d", len(hits))
	}
	fts, err := st.SearchFTS(ctx, "pg_promote", "fake|fake-embed|4", "simple", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(fts) == 0 {
		t.Fatal("expected fts hit")
	}
	if err := st.ClearChunks(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.ResetDim(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureDim(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if err := st.MigrateDown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeFromPreviousMigrationAndInterrupt(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.MigrateDown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertAPIKeyScoped(ctx, "reader", []byte("hash"), []string{"read"}); err != nil {
		t.Fatal(err)
	}
	src, err := st.UpsertSource(ctx, "dir", "/tmp/resume", "fake|fake-embed|4")
	if err != nil {
		t.Fatal(err)
	}
	run, err := st.CreateRun(ctx, src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InterruptRunning(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "interrupted" {
		t.Fatalf("status %s", got.Status)
	}
}
