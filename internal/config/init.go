package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// InitOptions controls cairn init.
type InitOptions struct {
	Path           string
	Provider       string
	NonInteractive bool
	Force          bool
	In             io.Reader
	Out            io.Writer
}

// Init writes a working config for fake, Ollama, OpenAI-compatible, Anthropic, or OpenCode setups.
func Init(opt InitOptions) error {
	if opt.In == nil {
		opt.In = os.Stdin
	}
	if opt.Out == nil {
		opt.Out = os.Stdout
	}
	if opt.Path == "" {
		opt.Path = "cairn.yaml"
	}
	if _, err := os.Stat(opt.Path); err == nil && !opt.Force {
		return fmt.Errorf("%s already exists: pass --force to overwrite, or edit the file", opt.Path)
	}
	provider := strings.ToLower(strings.TrimSpace(opt.Provider))
	if provider == "" && !opt.NonInteractive {
		if _, err := fmt.Fprint(opt.Out, "Provider [fake|ollama|openai|anthropic|opencode] (default fake): "); err != nil {
			return err
		}
		sc := bufio.NewScanner(opt.In)
		if sc.Scan() {
			provider = strings.ToLower(strings.TrimSpace(sc.Text()))
		}
	}
	if provider == "" {
		provider = "fake"
	}
	body, err := starterFor(provider)
	if err != nil {
		return err
	}
	return os.WriteFile(opt.Path, []byte(body), 0o600)
}

func starterFor(provider string) (string, error) {
	switch provider {
	case "fake":
		return starterYAML + `ingest:
  respect_gitignore: true
`, nil
	case "ollama":
		return `# Cairn Ollama configuration. Start Ollama and pull the models first.
server:
  addr: "127.0.0.1:8080"
database:
  url: postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
embed:
  provider: ollama
  model: nomic-embed-text
  dim: 768
  base_url: http://127.0.0.1:11434
chat:
  provider: ollama
  model: qwen3:8b
  base_url: http://127.0.0.1:11434
retrieve:
  top_k: 5
`, nil
	case "openai":
		return `# Cairn OpenAI-compatible configuration. Set CAIRN_EMBED_API_KEY, CAIRN_CHAT_API_KEY, or OPENAI_API_KEY.
server:
  addr: "127.0.0.1:8080"
database:
  url: postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
embed:
  provider: openai
  model: text-embedding-3-small
  dim: 1536
  base_url: https://api.openai.com/v1
chat:
  provider: openai
  model: gpt-4o-mini
  base_url: https://api.openai.com/v1
`, nil
	case "anthropic":
		return `# Cairn Anthropic chat with a local or OpenAI-compatible embedder. Set CAIRN_CHAT_API_KEY or ANTHROPIC_API_KEY.
server:
  addr: "127.0.0.1:8080"
database:
  url: postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
embed:
  provider: ollama
  model: nomic-embed-text
  dim: 768
  base_url: http://127.0.0.1:11434
chat:
  provider: anthropic
  model: claude-sonnet-4-5
`, nil
	case "opencode":
		return `# Cairn OpenCode chat with a local embedder. Set CAIRN_CHAT_API_KEY or OPENCODE_API_KEY.
# OpenCode Go: set chat.base_url to https://opencode.ai/inference/go/openai/v1
server:
  addr: "127.0.0.1:8080"
database:
  url: postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
embed:
  provider: ollama
  model: nomic-embed-text
  dim: 768
  base_url: http://127.0.0.1:11434
chat:
  provider: opencode
  model: glm-5.3-flash
  base_url: https://opencode.ai/inference/openai/v1
`, nil
	default:
		return "", fmt.Errorf("unknown provider %q: use fake, ollama, openai, anthropic, or opencode", provider)
	}
}
