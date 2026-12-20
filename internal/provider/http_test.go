package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOpenAIEmbedAndChat(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/embeddings", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"index": 0, "embedding": []float32{0.1, 0.2}}},
		})
	})
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "ok [1]"}}},
			"usage":   map[string]int{"prompt_tokens": 3, "completion_tokens": 2},
		})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	emb := NewOpenAIEmbedder(ts.URL, "", "m", 2, 5*time.Second)
	vecs, err := emb.Embed(context.Background(), []string{"hello"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 1 || len(vecs[0]) != 2 {
		t.Fatalf("vecs %#v", vecs)
	}
	chat := NewOpenAIChat(ts.URL, "", "m", 5*time.Second)
	ch, err := chat.Generate(context.Background(), ChatRequest{User: "q"})
	if err != nil {
		t.Fatal(err)
	}
	text, usage, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	if text != "ok [1]" || usage.CompletionTokens != 2 {
		t.Fatalf("text %q usage %+v", text, usage)
	}
}

func TestOpenAIRetryThenFail(t *testing.T) {
	t.Parallel()
	n := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	t.Cleanup(ts.Close)
	emb := NewOpenAIEmbedder(ts.URL, "", "m", 2, 2*time.Second)
	if _, err := emb.Embed(context.Background(), []string{"x"}); err == nil {
		t.Fatal("expected error")
	}
	if n < 3 {
		t.Fatalf("retries %d", n)
	}
}

func TestOllamaEmbed(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"embedding": []float32{1, 0}})
	}))
	t.Cleanup(ts.Close)
	emb := NewOllamaEmbedder(ts.URL, "nomic", 2, 5*time.Second)
	vecs, err := emb.Embed(context.Background(), []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs[0]) != 2 {
		t.Fatalf("%v", vecs)
	}
}
