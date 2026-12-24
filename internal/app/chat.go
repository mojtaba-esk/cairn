package app

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/provider"
)

// ChatChoice is an optional per-request chat provider and model.
type ChatChoice struct {
	Provider string
	Model    string
}

// ChatProviderStatus is one selectable chat backend.
type ChatProviderStatus struct {
	ID           string   `json:"id"`
	Ready        bool     `json:"ready"`
	Reason       string   `json:"reason,omitempty"`
	DefaultModel string   `json:"default_model"`
	Models       []string `json:"models"`
}

// ChatCatalog is the UI/API view of chat providers and models.
type ChatCatalog struct {
	Provider  string               `json:"provider"`
	Model     string               `json:"model"`
	Providers []ChatProviderStatus `json:"providers"`
}

// ChatFor returns the default chat backend or a cached override.
func (a *App) ChatFor(choice ChatChoice) (provider.Chat, ChatChoice, error) {
	cfg, err := a.chatConfig(choice)
	if err != nil {
		return nil, ChatChoice{}, err
	}
	resolved := ChatChoice{Provider: cfg.Provider, Model: cfg.Model}
	if a.Chat != nil && cfg.Provider == a.Cfg.Chat.Provider && cfg.Model == a.Cfg.Chat.Model && cfg.BaseURL == a.Cfg.Chat.BaseURL && cfg.APIKey == a.Cfg.Chat.APIKey {
		return a.Chat, resolved, nil
	}
	key := cfg.Provider + "|" + cfg.Model + "|" + cfg.BaseURL
	a.chatMu.Lock()
	defer a.chatMu.Unlock()
	if a.chats == nil {
		a.chats = map[string]provider.Chat{}
	}
	if chat, ok := a.chats[key]; ok {
		return chat, resolved, nil
	}
	chat, err := provider.NewChat(cfg)
	if err != nil {
		return nil, ChatChoice{}, err
	}
	a.chats[key] = chat
	return chat, resolved, nil
}

// ListChat builds the selectable provider and model catalog.
func (a *App) ListChat(ctx context.Context) ChatCatalog {
	out := ChatCatalog{Provider: a.Cfg.Chat.Provider, Model: a.Cfg.Chat.Model}
	out.Providers = make([]ChatProviderStatus, len(provider.ChatProviders))
	var wg sync.WaitGroup
	for i, id := range provider.ChatProviders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out.Providers[i] = a.chatStatus(ctx, id)
		}()
	}
	wg.Wait()
	return out
}

func (a *App) chatStatus(ctx context.Context, id string) ChatProviderStatus {
	cfg, err := a.chatConfig(ChatChoice{Provider: id})
	st := ChatProviderStatus{ID: id, DefaultModel: cfg.Model, Models: []string{}}
	if cfg.Model != "" {
		st.Models = []string{cfg.Model}
	}
	if err != nil {
		st.Reason = err.Error()
		return st
	}
	models, listErr := provider.ListChatModels(ctx, cfg.Provider, cfg.BaseURL, cfg.APIKey)
	if listErr != nil {
		if id == "fake" || id == a.Cfg.Chat.Provider {
			st.Ready = true
		} else {
			st.Reason = "could not list models"
		}
		return st
	}
	st.Ready = true
	st.Models = uniqueModels(append(models, cfg.Model))
	return st
}

func (a *App) chatConfig(choice ChatChoice) (config.ProviderConfig, error) {
	providerName := strings.TrimSpace(choice.Provider)
	model := strings.TrimSpace(choice.Model)
	if providerName == "" {
		providerName = a.Cfg.Chat.Provider
	}
	if !provider.ValidChatProvider(providerName) {
		return config.ProviderConfig{}, fmt.Errorf("unknown chat provider %q", providerName)
	}
	if model == "" {
		if providerName == a.Cfg.Chat.Provider && a.Cfg.Chat.Model != "" {
			model = a.Cfg.Chat.Model
		} else {
			model = provider.DefaultChatModel(providerName)
		}
	}
	if !provider.ValidChatModel(model) {
		return config.ProviderConfig{}, fmt.Errorf("invalid chat model %q", model)
	}
	cfg := config.ProviderConfig{
		Provider: providerName,
		Model:    model,
		Timeout:  a.Cfg.Chat.Timeout,
	}
	if providerName == a.Cfg.Chat.Provider {
		cfg.BaseURL = a.Cfg.Chat.BaseURL
		cfg.APIKey = a.Cfg.Chat.APIKey
	} else {
		cfg.APIKey = providerEnvKey(providerName)
		if providerName == "ollama" && a.Cfg.Embed.Provider == "ollama" {
			cfg.BaseURL = a.Cfg.Embed.BaseURL
		}
	}
	if needsChatKey(providerName) && cfg.APIKey == "" {
		return cfg, fmt.Errorf("%s", chatKeyHint(providerName))
	}
	return cfg, nil
}

func needsChatKey(providerName string) bool {
	return providerName == "anthropic" || providerName == "opencode"
}

func chatKeyHint(providerName string) string {
	switch providerName {
	case "anthropic":
		return "anthropic api key missing: set CAIRN_CHAT_API_KEY or ANTHROPIC_API_KEY"
	case "opencode":
		return "opencode api key missing: set CAIRN_CHAT_API_KEY or OPENCODE_API_KEY"
	default:
		return providerName + " api key missing"
	}
}

func providerEnvKey(providerName string) string {
	switch providerName {
	case "openai":
		return os.Getenv("OPENAI_API_KEY")
	case "anthropic":
		return os.Getenv("ANTHROPIC_API_KEY")
	case "opencode":
		return os.Getenv("OPENCODE_API_KEY")
	default:
		return ""
	}
}

func uniqueModels(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range in {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}
