package provider

import (
	"context"
	"testing"
)

func TestRecorderLiveThenReplay(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	live := Recorder{Dir: dir, Embedder: FakeEmbedder{Dim: 8, Model: "fake-embed"}, Chatter: FakeChat{}, Live: true}
	vecs, err := live.Embed(context.Background(), []string{"hello"})
	if err != nil {
		t.Fatal(err)
	}
	replay := Recorder{Dir: dir, Embedder: FakeEmbedder{Dim: 8, Model: "fake-embed"}, Chatter: FakeChat{}, Replay: true}
	got, err := replay.Embed(context.Background(), []string{"hello"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0]) != len(vecs[0]) {
		t.Fatal("dim")
	}
	ch, err := live.Generate(context.Background(), ChatRequest{User: "<<<SOURCE 1 path=\"a\" heading=\"\" lines=1-1>>>\npromote the replica\n<<<END SOURCE>>>\n[1]\n"})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	ch2, err := replay.Generate(context.Background(), ChatRequest{User: "<<<SOURCE 1 path=\"a\" heading=\"\" lines=1-1>>>\npromote the replica\n<<<END SOURCE>>>\n[1]\n"})
	if err != nil {
		t.Fatal(err)
	}
	text2, _, err := Collect(context.Background(), ch2)
	if err != nil {
		t.Fatal(err)
	}
	if text != text2 {
		t.Fatalf("%q vs %q", text, text2)
	}
}
