package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAnthropicChat(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"not_found_error","message":"missing"}}`))
			return
		}
		if r.Header.Get("x-api-key") != "test-key" && r.Header.Get("Authorization") != "Bearer test-key" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"authentication_error","message":"missing key"}}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"bad json"}}`))
			return
		}
		if req["model"] != "claude-test" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"bad model"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":            "msg_1",
			"type":          "message",
			"role":          "assistant",
			"content":       []map[string]string{{"type": "text", "text": "cited [1]"}},
			"model":         "claude-test",
			"stop_reason":   "end_turn",
			"stop_sequence": nil,
			"usage":         map[string]int{"input_tokens": 4, "output_tokens": 3},
		})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	chat := NewAnthropicChat(ts.URL, "test-key", "claude-test", 5*time.Second)
	ch, err := chat.Generate(context.Background(), ChatRequest{System: "sys", User: "q"})
	if err != nil {
		t.Fatal(err)
	}
	text, usage, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	if text != "cited [1]" || usage.PromptTokens != 4 || usage.CompletionTokens != 3 {
		t.Fatalf("text %q usage %+v", text, usage)
	}
}
