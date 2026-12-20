// Package provider defines embedding and chat backends plus fake, replay, OpenAI-compatible, Ollama, and Anthropic adapters.
package provider

import (
	"context"
	"fmt"
)

// Embedder turns text into vectors.
type Embedder interface {
	Embed(ctx context.Context, inputs []string) ([][]float32, error)
	Fingerprint() string
}

// Token is a streamed chat token.
type Token struct {
	Text  string
	Done  bool
	Usage Usage
	Err   error
}

// Usage records token accounting when the provider reports it.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// ChatRequest is a generation request.
type ChatRequest struct {
	System      string
	User        string
	Temperature float64
	MaxTokens   int
}

// Chat generates tokens.
type Chat interface {
	Generate(ctx context.Context, req ChatRequest) (<-chan Token, error)
}

// Collect drains a token stream into a full string.
func Collect(ctx context.Context, ch <-chan Token) (string, Usage, error) {
	var out string
	var usage Usage
	for {
		select {
		case <-ctx.Done():
			return out, usage, ctx.Err()
		case tok, ok := <-ch:
			if !ok {
				return out, usage, nil
			}
			if tok.Err != nil {
				return out, usage, tok.Err
			}
			out += tok.Text
			if tok.Done {
				usage = tok.Usage
			}
		}
	}
}

// Fingerprint formats provider|model|dim.
func Fingerprint(provider, model string, dim int) string {
	return fmt.Sprintf("%s|%s|%d", provider, model, dim)
}
