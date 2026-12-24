package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// AnthropicChat uses the official Anthropic Messages API. It does not embed.
type AnthropicChat struct {
	client anthropic.Client
	Model  string
}

// NewAnthropicChat constructs an Anthropic chat client. An empty base uses the official API.
func NewAnthropicChat(base, apiKey, model string, timeout time.Duration) AnthropicChat {
	opts := []option.RequestOption{}
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	if timeout > 0 {
		opts = append(opts, option.WithRequestTimeout(timeout))
	}
	if base != "" {
		opts = append(opts, option.WithBaseURL(base))
	}
	return AnthropicChat{client: anthropic.NewClient(opts...), Model: model}
}

// Generate implements Chat.
func (a AnthropicChat) Generate(ctx context.Context, req ChatRequest) (<-chan Token, error) {
	maxTok := req.MaxTokens
	if maxTok == 0 {
		maxTok = 512
	}
	msg, err := a.client.Messages.New(ctx, anthropic.MessageNewParams{
		MaxTokens: int64(maxTok),
		Model:     anthropic.Model(a.Model),
		System: []anthropic.TextBlockParam{
			{Text: req.System},
		},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(req.User)),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("anthropic chat: %w", err)
	}
	var text string
	for _, block := range msg.Content {
		text += block.Text
	}
	ch := make(chan Token, 2)
	go func() {
		defer close(ch)
		ch <- Token{Text: text}
		ch <- Token{Done: true, Usage: Usage{
			PromptTokens:     int(msg.Usage.InputTokens),
			CompletionTokens: int(msg.Usage.OutputTokens),
		}}
	}()
	return ch, nil
}
