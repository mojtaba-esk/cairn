package retrieve

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/mojtaba-esk/cairn/internal/store"
)

func TestDiversifyAndPack(t *testing.T) {
	t.Parallel()
	doc := uuid.New()
	hits := []store.Chunk{
		{ID: uuid.New(), DocumentID: doc, Text: "same text", TokenCount: 4},
		{ID: uuid.New(), DocumentID: doc, Text: "same text", TokenCount: 4},
		{ID: uuid.New(), DocumentID: doc, Text: "other", TokenCount: 4},
		{ID: uuid.New(), DocumentID: doc, Text: "third", TokenCount: 4},
		{ID: uuid.New(), DocumentID: doc, Text: "fourth", TokenCount: 4},
	}
	got := Diversify(hits, 3)
	if len(got) != 3 {
		t.Fatalf("diversify %d", len(got))
	}
	packed := Pack(got, 8, nil)
	if len(packed) != 2 {
		t.Fatalf("pack %d", len(packed))
	}
}

func TestShuffleAndRerank(t *testing.T) {
	t.Parallel()
	hits := []store.Chunk{
		{ID: uuid.New(), Text: "alpha"},
		{ID: uuid.New(), Text: "payments failover replica"},
		{ID: uuid.New(), Text: "zeta"},
	}
	shuffled := shuffle(hits)
	if len(shuffled) != 3 {
		t.Fatal("shuffle len")
	}
	out, err := LexicalReranker{}.Rerank(context.Background(), "payments failover", hits)
	if err != nil {
		t.Fatal(err)
	}
	if out[0].Text != "payments failover replica" {
		t.Fatalf("rerank %q", out[0].Text)
	}
}
