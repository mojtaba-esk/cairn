package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// ChatProviders is the set of chat backends the UI can select.
var ChatProviders = []string{"fake", "ollama", "openai", "anthropic", "opencode"}

// ValidChatProvider reports whether name is a known chat backend.
func ValidChatProvider(name string) bool {
	for _, p := range ChatProviders {
		if p == name {
			return true
		}
	}
	return false
}

// ValidChatModel reports whether a client-supplied model id is safe to send upstream.
func ValidChatModel(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for i, r := range name {
		if i == 0 && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._:/-", r) {
			continue
		}
		return false
	}
	return true
}

// DefaultChatModel is used when a provider is selected without a model.
func DefaultChatModel(provider string) string {
	switch provider {
	case "fake":
		return "fake-chat"
	case "ollama":
		return "qwen3:8b"
	case "openai":
		return "gpt-4o-mini"
	case "anthropic":
		return "claude-sonnet-4-5"
	case "opencode":
		return "glm-5.3-flash"
	default:
		return ""
	}
}

// ListChatModels fetches model ids from the provider. A listing failure returns
// the error so callers can still offer the configured default.
func ListChatModels(ctx context.Context, provider, base, apiKey string) ([]string, error) {
	switch provider {
	case "fake":
		return []string{DefaultChatModel("fake")}, nil
	case "ollama":
		if base == "" {
			base = "http://127.0.0.1:11434"
		}
		return listOllamaModels(ctx, strings.TrimRight(base, "/"))
	case "openai":
		if base == "" {
			base = "https://api.openai.com/v1"
		}
		return listOpenAIModels(ctx, strings.TrimRight(base, "/")+"/models", apiKey, nil)
	case "opencode":
		if base == "" {
			base = OpenCodeConsoleBase
		}
		return listOpenAIModels(ctx, strings.TrimRight(base, "/")+"/models", apiKey, map[string]string{
			"x-opencode-session": "ses_cairn_catalog",
		})
	case "anthropic":
		if base == "" {
			base = "https://api.anthropic.com"
		}
		return listAnthropicModels(ctx, strings.TrimRight(base, "/")+"/v1/models", apiKey)
	default:
		return nil, fmt.Errorf("unknown chat provider %q", provider)
	}
}

func listOllamaModels(ctx context.Context, base string) ([]string, error) {
	var body struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := getJSON(ctx, base+"/api/tags", "", nil, &body); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range body.Models {
		if keepChatModel(m.Name) {
			out = append(out, m.Name)
		}
	}
	return out, nil
}

func listOpenAIModels(ctx context.Context, url, apiKey string, extra map[string]string) ([]string, error) {
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := getJSON(ctx, url, apiKey, extra, &body); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range body.Data {
		if keepChatModel(m.ID) {
			out = append(out, m.ID)
		}
	}
	return out, nil
}

func listAnthropicModels(ctx context.Context, url, apiKey string) ([]string, error) {
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	headers := map[string]string{
		"anthropic-version": "2023-06-01",
	}
	if apiKey != "" {
		headers["x-api-key"] = apiKey
	}
	if err := getJSON(ctx, url, "", headers, &body); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range body.Data {
		if keepChatModel(m.ID) {
			out = append(out, m.ID)
		}
	}
	return out, nil
}

func keepChatModel(id string) bool {
	if id == "" {
		return false
	}
	low := strings.ToLower(id)
	for _, skip := range []string{"embed", "whisper", "tts", "dall-e", "moderation", "transcribe", "realtime"} {
		if strings.Contains(low, skip) {
			return false
		}
	}
	return true
}

func getJSON(ctx context.Context, url, apiKey string, extra map[string]string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "cairn")
	req.Header.Set("Accept", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s returned %d", url, resp.StatusCode)
	}
	if err := json.Unmarshal(b, dest); err != nil {
		return fmt.Errorf("decode models: %w", err)
	}
	return nil
}
