//go:build integration

package retrieve_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/retrieve"
	"github.com/mojtaba-esk/cairn/internal/store"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestHybridRetrieve(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureDim(ctx, 32); err != nil {
		t.Fatal(err)
	}
	emb := provider.FakeEmbedder{Dim: 32, Model: "fake-embed"}
	src, err := st.UpsertSource(ctx, "dir", "/tmp/r", emb.Fingerprint())
	if err != nil {
		t.Fatal(err)
	}
	text := "fail over the payments database and promote the replica"
	vecs, err := emb.Embed(ctx, []string{text, "unrelated kafka topic"})
	if err != nil {
		t.Fatal(err)
	}
	doc := store.Document{ID: uuid.New(), SourceID: src.ID, Path: "payments-db.md", ContentHash: "h", Status: "indexed"}
	chunks := []store.Chunk{
		{ID: uuid.New(), Ordinal: 0, Text: text, HeadingTrail: []string{"Failover"}, HeadingAnchor: "failover", StartLine: 1, EndLine: 2, TokenCount: 10, Embedding: vecs[0], EmbeddingFingerprint: emb.Fingerprint()},
		{ID: uuid.New(), Ordinal: 1, Text: "unrelated kafka topic", HeadingTrail: []string{"Kafka"}, HeadingAnchor: "kafka", StartLine: 3, EndLine: 4, TokenCount: 4, Embedding: vecs[1], EmbeddingFingerprint: emb.Fingerprint()},
	}
	if err := st.ReplaceDocument(ctx, doc, chunks, "simple"); err != nil {
		t.Fatal(err)
	}
	qvecs, err := emb.Embed(ctx, []string{"fail over payments database"})
	if err != nil {
		t.Fatal(err)
	}
	hits, err := retrieve.Hybrid{Store: st}.Retrieve(ctx, retrieve.Query{
		Text: "How do I fail over the payments database?", Embedding: qvecs[0], Fingerprint: emb.Fingerprint(),
		TopK: 2, RRFK: 60, FTSLanguage: "simple", EFSearch: 40, Diversity: 3, TokenBudget: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 {
		t.Fatal("no hits")
	}
	if len(hits) > 2 {
		t.Fatalf("returned %d hits; top_k is 2", len(hits))
	}
}
