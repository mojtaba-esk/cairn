package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/provider"
)

// Chat completions is OpenAI-compatible enough for chat UIs.
// The last user message is the question. Earlier user/assistant turns become history.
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
	question, history := splitChat(body.Messages)
	if question == "" {
		writeProblem(w, http.StatusBadRequest, "invalid request", "messages must include a user text turn")
		return
	}
	history, err := generate.NormalizeHistory(history)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid history", err.Error())
		return
	}
	model := body.Model
	if model == "" {
		model = "cairn"
	}
	if body.Stream {
		s.chatCompletionsStream(w, r, model, question, history)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.askDeadline())
	defer cancel()
	res, err := s.App.AskHistory(ctx, question, history)
	if err != nil {
		s.logInternal(r, "ask failed", err)
		writeProblem(w, http.StatusBadGateway, "ask failed", publicAskError(err))
		return
	}
	writeJSON(w, http.StatusOK, completionPayload(model, res.Answer, res.Citations, res.Abstained, res.Usage, false))
}

func (s *Server) chatCompletionsStream(w http.ResponseWriter, r *http.Request, model, question string, history []generate.Turn) {
	ctx, cancel := context.WithTimeout(r.Context(), s.askDeadline())
	defer cancel()
	stream := newSSEStream(w)
	stop := stream.keepAlive(ctx)
	defer stop()
	id := "chatcmpl-" + uuid.NewString()
	created := time.Now().Unix()
	writeSSE := func(payload any) {
		b, _ := json.Marshal(payload)
		stream.data(string(b))
	}
	hits, abstained, tokens, err := s.App.AskStreamHistory(ctx, question, history)
	if err != nil {
		s.logInternal(r, "ask failed", err)
		writeSSE(map[string]any{"error": publicAskError(err)})
		return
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
		stream.data("[DONE]")
		_ = hits
		return
	}
	var collected strings.Builder
	for tok := range tokens {
		if tok.Err != nil {
			s.logInternal(r, "ask failed", tok.Err)
			writeSSE(map[string]any{"error": publicAskError(tok.Err)})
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
	cites := parsed.Citations
	if generate.ModelUnknown(parsed.Answer) {
		abstained = true
		cites = []generate.Citation{}
	}
	writeSSE(map[string]any{
		"id": id, "object": "chat.completion.chunk", "created": created, "model": model,
		"choices":         []map[string]any{{"index": 0, "delta": map[string]string{}, "finish_reason": "stop"}},
		"cairn_citations": cites,
		"cairn_abstained": abstained,
	})
	stream.data("[DONE]")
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
		"cairn_note":      "The last user message is the question. Earlier turns are used as chat history. Citations are a Cairn extension field.",
	}
}

func lastUserText(messages []struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}) string {
	q, _ := splitChat(messages)
	return q
}

func splitChat(messages []struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}) (string, []generate.Turn) {
	last := -1
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" && messageText(messages[i].Content) != "" {
			last = i
			break
		}
	}
	if last < 0 {
		return "", nil
	}
	var history []generate.Turn
	for i := 0; i < last; i++ {
		role := strings.ToLower(strings.TrimSpace(messages[i].Role))
		if role != "user" && role != "assistant" {
			continue
		}
		text := messageText(messages[i].Content)
		if text == "" {
			continue
		}
		history = append(history, generate.Turn{Role: role, Content: text})
	}
	return messageText(messages[last].Content), history
}

func messageText(content any) string {
	switch v := content.(type) {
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
	default:
		return ""
	}
}
