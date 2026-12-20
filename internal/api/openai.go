package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/provider"
)

// Chat completions is OpenAI-compatible enough for chat UIs.
// Retrieval uses the last user message only. Earlier turns are ignored.
func (s *Server) chatCompletions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model    string `json:"model"`
		Stream   bool   `json:"stream"`
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid json", err.Error())
		return
	}
	question := lastUserText(body.Messages)
	if question == "" {
		writeProblem(w, http.StatusBadRequest, "invalid request", "messages must include a user text turn")
		return
	}
	model := body.Model
	if model == "" {
		model = "cairn"
	}
	if body.Stream {
		s.chatCompletionsStream(w, r, model, question)
		return
	}
	res, err := s.App.Ask(r.Context(), question)
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "ask failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, completionPayload(model, res.Answer, res.Citations, res.Abstained, res.Usage, false))
}

func (s *Server) chatCompletionsStream(w http.ResponseWriter, r *http.Request, model, question string) {
	flusher, _ := w.(http.Flusher)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	hits, abstained, tokens, err := s.App.AskStream(r.Context(), question)
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "ask failed", err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	id := "chatcmpl-" + uuid.NewString()
	created := time.Now().Unix()
	writeSSE := func(payload any) {
		b, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		flush()
	}
	writeSSE(map[string]any{
		"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
		"choices": []map[string]any{{"index": 0, "delta": map[string]string{"role": "assistant"}, "finish_reason": nil}},
	})
	if abstained {
		writeSSE(map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
			"choices":         []map[string]any{{"index": 0, "delta": map[string]string{"content": generate.AbstainMessage}, "finish_reason": nil}},
			"cairn_citations": []generate.Citation{},
			"cairn_abstained": true,
		})
		writeSSE(map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
			"choices": []map[string]any{{"index": 0, "delta": map[string]string{}, "finish_reason": "stop"}},
		})
		_, _ = fmt.Fprintf(w, "data: [DONE]\n\n")
		flush()
		_ = hits
		return
	}
	var collected strings.Builder
	for tok := range tokens {
		if tok.Err != nil {
			writeSSE(map[string]any{"error": tok.Err.Error()})
			return
		}
		if tok.Text == "" {
			continue
		}
		collected.WriteString(tok.Text)
		writeSSE(map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
			"choices": []map[string]any{{"index": 0, "delta": map[string]string{"content": tok.Text}, "finish_reason": nil}},
		})
	}
	parsed := generate.ParseCitations(collected.String(), hits)
	writeSSE(map[string]any{
		"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
		"choices":         []map[string]any{{"index": 0, "delta": map[string]string{}, "finish_reason": "stop"}},
		"cairn_citations": parsed.Citations,
		"cairn_abstained": false,
	})
	_, _ = fmt.Fprintf(w, "data: [DONE]\n\n")
	flush()
}

func completionPayload(model, answer string, cites []generate.Citation, abstained bool, usage provider.Usage, stream bool) map[string]any {
	_ = stream
	return map[string]any{
		"id":      "chatcmpl-" + uuid.NewString(),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]any{{
			"index":         0,
			"message":       map[string]string{"role": "assistant", "content": answer},
			"finish_reason": "stop",
		}},
		"usage": map[string]int{
			"prompt_tokens":     usage.PromptTokens,
			"completion_tokens": usage.CompletionTokens,
			"total_tokens":      usage.PromptTokens + usage.CompletionTokens,
		},
		"cairn_citations": cites,
		"cairn_abstained": abstained,
		"cairn_note":      "Retrieval uses the last user message only. Citations are a Cairn extension field.",
	}
}

func lastUserText(messages []struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != "user" {
			continue
		}
		switch v := messages[i].Content.(type) {
		case string:
			return strings.TrimSpace(v)
		case []any:
			var b strings.Builder
			for _, part := range v {
				m, ok := part.(map[string]any)
				if !ok {
					continue
				}
				if m["type"] == "text" {
					if t, ok := m["text"].(string); ok {
						b.WriteString(t)
					}
				}
			}
			return strings.TrimSpace(b.String())
		}
	}
	return ""
}
