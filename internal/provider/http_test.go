package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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
	var n atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	t.Cleanup(ts.Close)
	emb := NewOpenAIEmbedder(ts.URL, "", "m", 2, 2*time.Second)
	if _, err := emb.Embed(context.Background(), []string{"x"}); err == nil {
		t.Fatal("expected error")
	}
	if n.Load() < 3 {
		t.Fatalf("retries %d", n.Load())
	}
}

func TestNoRetryOnTimeout(t *testing.T) {
	t.Parallel()
	var n atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		time.Sleep(200 * time.Millisecond)
	}))
	t.Cleanup(ts.Close)
	emb := NewOpenAIEmbedder(ts.URL, "", "m", 2, 50*time.Millisecond)
	if _, err := emb.Embed(context.Background(), []string{"x"}); err == nil {
		t.Fatal("expected timeout")
	}
	if n.Load() != 1 {
		t.Fatalf("timeout retries %d", n.Load())
	}
}

func TestOpenAIChatContentPartsAndMaxCompletionTokens(t *testing.T) {
	t.Parallel()
	var sawMaxCompletion atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["max_tokens"]; ok && !sawMaxCompletion.Load() {
			http.Error(w, `unsupported parameter max_tokens; use max_completion_tokens`, http.StatusBadRequest)
			return
		}
		if _, ok := body["max_completion_tokens"]; ok {
			sawMaxCompletion.Store(true)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": []map[string]string{{"type": "text", "text": "part [1]"}},
				},
			}},
			"usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 2},
		})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	chat := NewOpenAIChat(ts.URL, "k", "m", 5*time.Second)
	ch, err := chat.Generate(context.Background(), ChatRequest{User: "q"})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	if text != "part [1]" || !sawMaxCompletion.Load() {
		t.Fatalf("text %q retry %v", text, sawMaxCompletion.Load())
	}
}

func TestOpenCodeChatSendsSession(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer oc-key" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("x-opencode-session") == "" {
			http.Error(w, "session", http.StatusBadRequest)
			return
		}
		if r.Header.Get("User-Agent") != "cairn" {
			http.Error(w, "ua", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "ok [1]"}}},
		})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	chat := NewOpenCodeChat(ts.URL, "oc-key", "glm-5.3-flash", 5*time.Second)
	ch, err := chat.Generate(context.Background(), ChatRequest{User: "q"})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	if text != "ok [1]" {
		t.Fatalf("text %q", text)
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
