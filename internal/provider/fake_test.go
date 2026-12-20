package provider

import (
	"context"
	"testing"
)

func TestFakeEmbedDeterministic(t *testing.T) {
	t.Parallel()
	e := FakeEmbedder{Dim: 32, Model: "fake-embed"}
	a, err := e.Embed(context.Background(), []string{"fail over payments database"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.Embed(context.Background(), []string{"fail over payments database"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a[0]) != 32 {
		t.Fatalf("dim %d", len(a[0]))
	}
	for i := range a[0] {
		if a[0][i] != b[0][i] {
			t.Fatal("not deterministic")
		}
	}
}

func TestFakeChatCites(t *testing.T) {
	t.Parallel()
	ch, err := FakeChat{}.Generate(context.Background(), ChatRequest{User: "sources [1] hello"})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	if text == "" {
		t.Fatal("empty")
	}
}
