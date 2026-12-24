package provider

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type httpClient struct {
	base      string
	apiKey    string
	timeout   time.Duration
	client    *http.Client
	name      string
	headers   map[string]string
	failures  int
	openUntil time.Time
	mu        sync.Mutex
}

func newHTTP(name, base, apiKey string, timeout time.Duration) *httpClient {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &httpClient{
		base:    strings.TrimRight(base, "/"),
		apiKey:  apiKey,
		timeout: timeout,
		client:  &http.Client{Timeout: timeout},
		name:    name,
	}
}

func (h *httpClient) postJSON(ctx context.Context, path string, body any, dest any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if time.Now().Before(h.openUntil) {
		h.mu.Unlock()
		return fmt.Errorf("%s circuit open", h.name)
	}
	h.mu.Unlock()
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			var jitter [1]byte
			_, _ = cryptorand.Read(jitter[:])
			delay := time.Duration(50*(1<<attempt))*time.Millisecond + time.Duration(int(jitter[0])%40)*time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "cairn")
		if h.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+h.apiKey)
		}
		for k, v := range h.headers {
			req.Header.Set(k, v)
		}
		resp, err := h.client.Do(req)
		if err != nil {
			last = err
			if ctx.Err() != nil || isTimeout(err) {
				break
			}
			continue
		}
		b, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			last = readErr
			if ctx.Err() != nil || isTimeout(readErr) {
				break
			}
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			last = fmt.Errorf("%s %s: status %d", h.name, path, resp.StatusCode)
			continue
		}
		if resp.StatusCode >= 400 {
			return fmt.Errorf("%s %s: status %d: %s", h.name, path, resp.StatusCode, truncate(string(b), 200))
		}
		if dest == nil {
			return nil
		}
		if err := json.Unmarshal(b, dest); err != nil {
			return fmt.Errorf("%s decode: %w", h.name, err)
		}
		h.mu.Lock()
		h.failures = 0
		h.mu.Unlock()
		return nil
	}
	h.mu.Lock()
	h.failures++
	if h.failures >= 5 {
		h.openUntil = time.Now().Add(10 * time.Second)
		h.failures = 0
	}
	h.mu.Unlock()
	return fmt.Errorf("%s request failed: %w", h.name, last)
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// OpenAIEmbedder talks to any OpenAI-compatible embeddings endpoint.
type OpenAIEmbedder struct {
	http  *httpClient
	Model string
	Dim   int
}

// NewOpenAIEmbedder constructs an OpenAI-compatible embedder.
func NewOpenAIEmbedder(base, apiKey, model string, dim int, timeout time.Duration) OpenAIEmbedder {
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	return OpenAIEmbedder{http: newHTTP("openai", base, apiKey, timeout), Model: model, Dim: dim}
}

// Fingerprint implements Embedder.
func (o OpenAIEmbedder) Fingerprint() string {
	return Fingerprint("openai", o.Model, o.Dim)
}

type embedReq struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResp struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
}

// Embed implements Embedder.
func (o OpenAIEmbedder) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	var resp embedResp
	if err := o.http.postJSON(ctx, "/embeddings", embedReq{Model: o.Model, Input: inputs}, &resp); err != nil {
		return nil, err
	}
	if len(resp.Data) != len(inputs) {
		return nil, fmt.Errorf("openai embeddings: got %d vectors for %d inputs", len(resp.Data), len(inputs))
	}
	out := make([][]float32, len(inputs))
	for _, d := range resp.Data {
		if d.Index < 0 || d.Index >= len(out) {
			return nil, fmt.Errorf("openai embeddings: bad index %d", d.Index)
		}
		if o.Dim > 0 && len(d.Embedding) != o.Dim {
			return nil, fmt.Errorf("openai embeddings: got dim %d, want %d; run cairn doctor and reindex after a model change", len(d.Embedding), o.Dim)
		}
		out[d.Index] = d.Embedding
	}
	return out, nil
}

// OpenAIChat talks to any OpenAI-compatible chat completions endpoint.
type OpenAIChat struct {
	http  *httpClient
	Model string
}

// NewOpenAIChat constructs an OpenAI-compatible chat client.
func NewOpenAIChat(base, apiKey, model string, timeout time.Duration) OpenAIChat {
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	return OpenAIChat{http: newHTTP("openai", base, apiKey, timeout), Model: model}
}

type chatReq struct {
	Model               string        `json:"model"`
	Messages            []chatMessage `json:"messages"`
	Temperature         float64       `json:"temperature"`
	MaxTokens           int           `json:"max_tokens,omitempty"`
	MaxCompletionTokens int           `json:"max_completion_tokens,omitempty"`
	Stream              bool          `json:"stream"`
}

type chatMessage struct {
	Role    string      `json:"role"`
	Content chatContent `json:"content"`
}

// chatContent accepts a string or a list of text parts from chat completions.
type chatContent string

func (c *chatContent) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		*c = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*c = chatContent(s)
		return nil
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(b, &parts); err != nil {
		return err
	}
	var out strings.Builder
	for _, p := range parts {
		out.WriteString(p.Text)
	}
	*c = chatContent(out.String())
	return nil
}

type chatResp struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
}

// Generate implements Chat. Streaming is assembled from a non-stream call for the OpenAI adapter;
// the HTTP API still exposes SSE to Cairn clients.
func (o OpenAIChat) Generate(ctx context.Context, req ChatRequest) (<-chan Token, error) {
	var resp chatResp
	maxTok := req.MaxTokens
	if maxTok == 0 {
		maxTok = 512
	}
	body := chatReq{
		Model: o.Model,
		Messages: []chatMessage{
			{Role: "system", Content: chatContent(req.System)},
			{Role: "user", Content: chatContent(req.User)},
		},
		Temperature: req.Temperature,
		MaxTokens:   maxTok,
	}
	err := o.http.postJSON(ctx, "/chat/completions", body, &resp)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "max_completion_tokens") {
		body.MaxTokens = 0
		body.MaxCompletionTokens = maxTok
		err = o.http.postJSON(ctx, "/chat/completions", body, &resp)
	}
	if err != nil {
		return nil, err
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("openai chat: empty choices")
	}
	ch := make(chan Token, 2)
	go func() {
		defer close(ch)
		ch <- Token{Text: string(resp.Choices[0].Message.Content)}
		ch <- Token{Done: true, Usage: resp.Usage}
	}()
	return ch, nil
}

// OllamaEmbedder uses the native Ollama embeddings API.
type OllamaEmbedder struct {
	http  *httpClient
	Model string
	Dim   int
}

// NewOllamaEmbedder constructs an Ollama embedder.
func NewOllamaEmbedder(base, model string, dim int, timeout time.Duration) OllamaEmbedder {
	if base == "" {
		base = "http://127.0.0.1:11434"
	}
	return OllamaEmbedder{http: newHTTP("ollama", base, "", timeout), Model: model, Dim: dim}
}

// Fingerprint implements Embedder.
func (o OllamaEmbedder) Fingerprint() string {
	return Fingerprint("ollama", o.Model, o.Dim)
}

// Embed implements Embedder.
func (o OllamaEmbedder) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	out := make([][]float32, len(inputs))
	for i, in := range inputs {
		var resp struct {
			Embedding []float32 `json:"embedding"`
		}
		if err := o.http.postJSON(ctx, "/api/embeddings", map[string]string{"model": o.Model, "prompt": in}, &resp); err != nil {
			return nil, err
		}
		if o.Dim > 0 && len(resp.Embedding) != o.Dim {
			return nil, fmt.Errorf("ollama embeddings: got dim %d, want %d; run cairn doctor and reindex after a model change", len(resp.Embedding), o.Dim)
		}
		out[i] = resp.Embedding
	}
	return out, nil
}

// OllamaChat uses the native Ollama chat API.
type OllamaChat struct {
	http  *httpClient
	Model string
}

// NewOllamaChat constructs an Ollama chat client.
func NewOllamaChat(base, model string, timeout time.Duration) OllamaChat {
	if base == "" {
		base = "http://127.0.0.1:11434"
	}
	return OllamaChat{http: newHTTP("ollama", base, "", timeout), Model: model}
}

// Generate implements Chat.
func (o OllamaChat) Generate(ctx context.Context, req ChatRequest) (<-chan Token, error) {
	var resp struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		PromptEvalCount int `json:"prompt_eval_count"`
		EvalCount       int `json:"eval_count"`
	}
	err := o.http.postJSON(ctx, "/api/chat", map[string]any{
		"model":  o.Model,
		"stream": false,
		"think":  false,
		"messages": []chatMessage{
			{Role: "system", Content: chatContent(req.System)},
			{Role: "user", Content: chatContent(req.User)},
		},
		"options": map[string]any{"temperature": req.Temperature},
	}, &resp)
	if err != nil {
		return nil, err
	}
	ch := make(chan Token, 2)
	go func() {
		defer close(ch)
		ch <- Token{Text: resp.Message.Content}
		ch <- Token{Done: true, Usage: Usage{PromptTokens: resp.PromptEvalCount, CompletionTokens: resp.EvalCount}}
	}()
	return ch, nil
}
