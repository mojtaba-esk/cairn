package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidChatModel(t *testing.T) {
	t.Parallel()
	if !ValidChatModel("qwen3:8b") || !ValidChatModel("gpt-4o-mini") {
		t.Fatal("expected common model ids to pass")
	}
	if ValidChatModel("") || ValidChatModel("../etc") || ValidChatModel("bad model") {
		t.Fatal("expected unsafe model ids to fail")
	}
}

func TestListChatModels(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tags", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]string{{"name": "qwen3:8b"}, {"name": "nomic-embed-text"}},
		})
	})
	mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"id": "gpt-4o-mini"}, {"id": "text-embedding-3-small"}},
		})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	ollama, err := ListChatModels(context.Background(), "ollama", ts.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ollama) != 1 || ollama[0] != "qwen3:8b" {
		t.Fatalf("ollama %#v", ollama)
	}
	openai, err := ListChatModels(context.Background(), "openai", ts.URL, "k")
	if err != nil {
		t.Fatal(err)
	}
	if len(openai) != 1 || openai[0] != "gpt-4o-mini" {
		t.Fatalf("openai %#v", openai)
	}
}
