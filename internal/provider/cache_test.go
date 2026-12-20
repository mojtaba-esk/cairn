package provider

import (
	"context"
	"testing"
)

type countEmbed struct {
	FakeEmbedder
	calls int
}

func (c *countEmbed) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	c.calls++
	return c.FakeEmbedder.Embed(ctx, inputs)
}

func TestCachedEmbedderHits(t *testing.T) {
	t.Parallel()
	inner := &countEmbed{FakeEmbedder: FakeEmbedder{Dim: 8, Model: "fake-embed"}}
	c := NewCachedEmbedder(inner, 16)
	ctx := context.Background()
	a, err := c.Embed(ctx, []string{"alpha", "beta"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Embed(ctx, []string{"beta", "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	if inner.calls != 1 {
		t.Fatalf("calls %d", inner.calls)
	}
	if a[0][0] != b[1][0] || a[1][0] != b[0][0] {
		t.Fatal("cached vectors drifted")
	}
}
