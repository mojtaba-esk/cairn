package provider

import (
	"testing"
	"time"

	"github.com/mojtaba-esk/cairn/internal/config"
)

func TestNewChatProviders(t *testing.T) {
	t.Parallel()
	cases := []config.ProviderConfig{
		{Provider: "fake", Model: "fake"},
		{Provider: "openai", Model: "gpt-4o-mini", Timeout: time.Second},
		{Provider: "ollama", Model: "qwen3:8b", Timeout: time.Second},
		{Provider: "anthropic", Model: "claude-sonnet-4-5", APIKey: "k", Timeout: time.Second},
		{Provider: "opencode", Model: "glm-5.3-flash", APIKey: "k", Timeout: time.Second},
	}
	for _, cfg := range cases {
		if _, err := NewChat(cfg); err != nil {
			t.Fatalf("%s: %v", cfg.Provider, err)
		}
	}
	if _, err := NewChat(config.ProviderConfig{Provider: "unknown"}); err == nil {
		t.Fatal("expected unknown chat provider")
	}
}
