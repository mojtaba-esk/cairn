package ingest

import (
	"context"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/provider"
)

func TestEmbedBatches(t *testing.T) {
	t.Parallel()
	vecs, err := embedBatches(context.Background(), provider.FakeEmbedder{Dim: 8, Model: "fake-embed"}, []string{"a", "b", "c"}, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 3 {
		t.Fatalf("len %d", len(vecs))
	}
}
