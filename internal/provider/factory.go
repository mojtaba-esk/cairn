package provider

import (
	"fmt"
	"time"

	"github.com/mojtaba-esk/cairn/internal/config"
)

// NewEmbedder builds the configured embedder.
func NewEmbedder(cfg config.ProviderConfig) (Embedder, error) {
	switch cfg.Provider {
	case "fake":
		return FakeEmbedder{Dim: cfg.Dim, Model: cfg.Model}, nil
	case "openai":
		return NewOpenAIEmbedder(cfg.BaseURL, cfg.APIKey, cfg.Model, cfg.Dim, cfg.Timeout), nil
	case "ollama":
		return NewOllamaEmbedder(cfg.BaseURL, cfg.Model, cfg.Dim, cfg.Timeout), nil
	default:
		return nil, fmt.Errorf("unknown embed provider %q", cfg.Provider)
	}
}

// NewChat builds the configured chat backend.
func NewChat(cfg config.ProviderConfig) (Chat, error) {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	switch cfg.Provider {
	case "fake":
		return FakeChat{}, nil
	case "openai":
		return NewOpenAIChat(cfg.BaseURL, cfg.APIKey, cfg.Model, timeout), nil
	case "ollama":
		return NewOllamaChat(cfg.BaseURL, cfg.Model, timeout), nil
	case "anthropic":
		return NewAnthropicChat(cfg.BaseURL, cfg.APIKey, cfg.Model, timeout), nil
	case "opencode":
		return NewOpenCodeChat(cfg.BaseURL, cfg.APIKey, cfg.Model, timeout), nil
	default:
		return nil, fmt.Errorf("unknown chat provider %q", cfg.Provider)
	}
}
