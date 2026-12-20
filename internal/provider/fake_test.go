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

func TestFakeChatPicksOverlappingSource(t *testing.T) {
	t.Parallel()
	prompt := "Question:\nHow do I fail over the payments database?\n\nSources:\n" +
		"<<<SOURCE 1 path=\"kafka.md\" heading=\"Kafka\" lines=1-2>>>\nThe payments topic is payments.events.\n<<<END SOURCE>>>\n[1]\n\n" +
		"<<<SOURCE 2 path=\"payments-db.md\" heading=\"Failover\" lines=3-8>>>\nTo fail over the payments database, run pg_promote to promote the replica.\n<<<END SOURCE>>>\n[2]\n\n"
	ch, err := FakeChat{}.Generate(context.Background(), ChatRequest{User: prompt})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	if text != "To fail over the payments database, run pg_promote to promote the replica. [2]" {
		t.Fatalf("got %q", text)
	}
}
