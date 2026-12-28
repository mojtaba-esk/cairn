// Package config loads and validates cairn.yaml plus CAIRN_* environment overrides.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
)

const maxEmbedDim = 2000

// Config is the full process configuration.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Embed    ProviderConfig `yaml:"embed"`
	Chat     ProviderConfig `yaml:"chat"`
	Retrieve RetrieveConfig `yaml:"retrieve"`
	Chunk    ChunkConfig    `yaml:"chunk"`
	Ingest   IngestConfig   `yaml:"ingest"`
	Auth     AuthConfig     `yaml:"auth"`
	Obs      ObsConfig      `yaml:"obs"`
	Eval     EvalConfig     `yaml:"eval"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Addr           string        `yaml:"addr"`
	ReadTimeout    time.Duration `yaml:"read_timeout"`
	WriteTimeout   time.Duration `yaml:"write_timeout"`
	IdleTimeout    time.Duration `yaml:"idle_timeout"`
	RequestTimeout time.Duration `yaml:"request_timeout"`
	MaxBodyBytes   int64         `yaml:"max_body_bytes"`
	MaxConcurrent  int           `yaml:"max_concurrent_ingests"`
	UIEnabled      bool          `yaml:"ui_enabled"`
}

// DatabaseConfig holds Postgres settings.
type DatabaseConfig struct {
	URL string `yaml:"url"`
}

// ProviderConfig selects an embed or chat backend.
type ProviderConfig struct {
	Provider string        `yaml:"provider"`
	Model    string        `yaml:"model"`
	BaseURL  string        `yaml:"base_url"`
	APIKey   string        `yaml:"api_key"`
	Dim      int           `yaml:"dim"`
	Timeout  time.Duration `yaml:"timeout"`
}

// RetrieveConfig holds hybrid retrieval settings.
type RetrieveConfig struct {
	TopK          int     `yaml:"top_k"`
	RRFK          int     `yaml:"rrf_k"`
	FTSLanguage   string  `yaml:"fts_language"`
	DisableFTS    bool    `yaml:"disable_fts"`
	DisableVector bool    `yaml:"disable_vector"`
	MinScore      float64 `yaml:"min_score"`
	MinCoverage   float64 `yaml:"min_coverage"`
	DiversityCap  int     `yaml:"diversity_cap"`
	TokenBudget   int     `yaml:"token_budget"`
	EFSearch      int     `yaml:"ef_search"`
	Rerank        bool    `yaml:"rerank"`
	Shuffle       bool    `yaml:"shuffle"`
	ParentSection bool    `yaml:"parent_section"`
	CandidateK    int     `yaml:"candidate_k"`
	HeadingRank   bool    `yaml:"heading_rank"`
	Rewrite       bool    `yaml:"rewrite"`
	Expand        bool    `yaml:"expand"`
	VectorWeight  float64 `yaml:"vector_weight"`
	FTSWeight     float64 `yaml:"fts_weight"`
}

// ChunkConfig holds chunker settings.
type ChunkConfig struct {
	MaxTokens int `yaml:"max_tokens"`
	Overlap   int `yaml:"overlap"`
}

// IngestConfig holds ingest limits and globs.
type IngestConfig struct {
	Include          []string `yaml:"include"`
	Exclude          []string `yaml:"exclude"`
	MaxFileBytes     int64    `yaml:"max_file_bytes"`
	FollowSymlinks   bool     `yaml:"follow_symlinks"`
	RespectGitignore bool     `yaml:"respect_gitignore"`
	SecretsMode      string   `yaml:"secrets_mode"`
	AllowPrivate     bool     `yaml:"allow_private_urls"`
	URLAllowlist     []string `yaml:"url_allowlist"`
	AllowedRoots     []string `yaml:"allowed_roots"`
}

// ScopedKey is an API key with explicit scopes. Legacy keys without scopes are admin.
type ScopedKey struct {
	Key    string   `yaml:"key"`
	Scopes []string `yaml:"scopes"`
}

// AuthConfig holds optional static API keys (plaintext in env/config; hashed at rest).
type AuthConfig struct {
	Enabled    bool        `yaml:"enabled"`
	Keys       []string    `yaml:"keys"`
	ScopedKeys []ScopedKey `yaml:"scoped_keys"`
	RateRPS    float64     `yaml:"rate_rps"`
}

// ObsConfig holds logging and tracing.
type ObsConfig struct {
	Level        string `yaml:"level"`
	OTLPEndpoint string `yaml:"otlp_endpoint"`
	PprofEnabled bool   `yaml:"pprof_enabled"`
}

// EvalConfig holds optional judge settings.
type EvalConfig struct {
	JudgeEnabled bool   `yaml:"judge_enabled"`
	JudgeModel   string `yaml:"judge_model"`
	CassetteDir  string `yaml:"cassette_dir"`
}

// Default returns a starter configuration.
func Default() Config {
	return Config{
		Server: ServerConfig{
			Addr:           "127.0.0.1:8080",
			ReadTimeout:    30 * time.Second,
			WriteTimeout:   0,
			IdleTimeout:    120 * time.Second,
			RequestTimeout: 60 * time.Second,
			MaxBodyBytes:   1 << 20,
			MaxConcurrent:  2,
		},
		Database: DatabaseConfig{URL: "postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable"},
		Embed: ProviderConfig{
			Provider: "fake",
			Model:    "fake-embed",
			Dim:      384,
			Timeout:  30 * time.Second,
		},
		Chat: ProviderConfig{
			Provider: "fake",
			Model:    "fake-chat",
			Timeout:  60 * time.Second,
		},
		Retrieve: RetrieveConfig{
			TopK:         5,
			RRFK:         60,
			FTSLanguage:  "simple",
			MinScore:     0.01,
			MinCoverage:  0.25,
			DiversityCap: 6,
			TokenBudget:  1800,
			EFSearch:     40,
			CandidateK:   20,
			HeadingRank:  true,
			Expand:       true,
			VectorWeight: 1,
			FTSWeight:    0.75,
		},
		Chunk: ChunkConfig{MaxTokens: 256, Overlap: 32},
		Ingest: IngestConfig{
			Include: []string{
				"**/*.md", "**/*.txt", "**/*.html", "**/*.htm", "**/*.pdf",
				"**/*.go", "**/*.yaml", "**/*.yml", "**/*.json", "**/*.toml",
				"**/*.rst", "**/*.adoc", "**/*.asciidoc",
			},
			Exclude:          []string{"**/.git/**", "**/node_modules/**", "**/.agents/**", "**/.claude/**", "**/.cursor/**", "**/cairn.yaml", "**/.env", "**/.env.*"},
			MaxFileBytes:     8 << 20,
			RespectGitignore: true,
			SecretsMode:      "redact",
		},
		Auth: AuthConfig{RateRPS: 20},
		Obs:  ObsConfig{Level: "info"},
		Eval: EvalConfig{CassetteDir: "eval/cassettes"},
	}
}

// Load reads path if it exists, applies env overrides, and validates.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return Config{}, fmt.Errorf("read config: %w", err)
			}
		} else if err := yaml.Load(b, &cfg, yaml.WithKnownFields()); err != nil {
			return Config{}, fmt.Errorf("parse config: %w", err)
		}
	}
	applyEnv(&cfg)
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func applyEnv(cfg *Config) {
	set := func(key string, dst *string) {
		if v, ok := os.LookupEnv(key); ok {
			*dst = v
		}
	}
	set("CAIRN_SERVER_ADDR", &cfg.Server.Addr)
	set("CAIRN_DATABASE_URL", &cfg.Database.URL)
	set("CAIRN_EMBED_PROVIDER", &cfg.Embed.Provider)
	set("CAIRN_EMBED_MODEL", &cfg.Embed.Model)
	set("CAIRN_EMBED_BASE_URL", &cfg.Embed.BaseURL)
	set("CAIRN_EMBED_API_KEY", &cfg.Embed.APIKey)
	set("CAIRN_CHAT_PROVIDER", &cfg.Chat.Provider)
	set("CAIRN_CHAT_MODEL", &cfg.Chat.Model)
	set("CAIRN_CHAT_BASE_URL", &cfg.Chat.BaseURL)
	set("CAIRN_CHAT_API_KEY", &cfg.Chat.APIKey)
	set("CAIRN_OBS_LEVEL", &cfg.Obs.Level)
	set("CAIRN_OTLP_ENDPOINT", &cfg.Obs.OTLPEndpoint)
	if v, ok := os.LookupEnv("CAIRN_EMBED_DIM"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			cfg.Embed.Dim = 0
		} else {
			cfg.Embed.Dim = n
		}
	}
	if v, ok := os.LookupEnv("CAIRN_AUTH_KEYS"); ok && v != "" {
		cfg.Auth.Enabled = true
		var keys []string
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				keys = append(keys, part)
			}
		}
		cfg.Auth.Keys = keys
	}
	set("CAIRN_INGEST_SECRETS_MODE", &cfg.Ingest.SecretsMode)
	if v, ok := os.LookupEnv("CAIRN_INGEST_ALLOWED_ROOTS"); ok && v != "" {
		var roots []string
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				roots = append(roots, part)
			}
		}
		cfg.Ingest.AllowedRoots = roots
	}
	fallbackKey(&cfg.Embed.APIKey, cfg.Embed.Provider)
	fallbackKey(&cfg.Chat.APIKey, cfg.Chat.Provider)
}

func fallbackKey(dst *string, provider string) {
	if *dst != "" {
		return
	}
	switch provider {
	case "openai":
		*dst = os.Getenv("OPENAI_API_KEY")
	case "anthropic":
		*dst = os.Getenv("ANTHROPIC_API_KEY")
	case "opencode":
		*dst = os.Getenv("OPENCODE_API_KEY")
	}
}

// Validate checks required fields and safe ranges.
func (c Config) Validate() error {
	var errs []error
	if c.Database.URL == "" {
		errs = append(errs, errors.New("database.url is required"))
	}
	if c.Embed.Dim <= 0 || c.Embed.Dim > maxEmbedDim {
		errs = append(errs, fmt.Errorf("embed.dim must be between 1 and %d", maxEmbedDim))
	}
	switch c.Embed.Provider {
	case "fake", "openai", "ollama":
	default:
		errs = append(errs, fmt.Errorf("unknown embed.provider %q", c.Embed.Provider))
	}
	switch c.Chat.Provider {
	case "fake", "openai", "ollama", "anthropic", "opencode":
	default:
		errs = append(errs, fmt.Errorf("unknown chat.provider %q", c.Chat.Provider))
	}
	if c.Retrieve.TopK <= 0 {
		errs = append(errs, errors.New("retrieve.top_k must be > 0"))
	}
	if c.Retrieve.RRFK <= 0 {
		errs = append(errs, errors.New("retrieve.rrf_k must be > 0"))
	}
	if c.Retrieve.CandidateK < 0 {
		errs = append(errs, errors.New("retrieve.candidate_k must be >= 0"))
	}
	if c.Retrieve.VectorWeight < 0 || c.Retrieve.FTSWeight < 0 {
		errs = append(errs, errors.New("retrieve vector_weight and fts_weight must be >= 0"))
	}
	if c.Chunk.MaxTokens <= 0 {
		errs = append(errs, errors.New("chunk.max_tokens must be > 0"))
	}
	if c.Chunk.Overlap < 0 || c.Chunk.Overlap >= c.Chunk.MaxTokens {
		errs = append(errs, errors.New("chunk.overlap must be >= 0 and < max_tokens"))
	}
	if c.Retrieve.FTSLanguage == "" {
		errs = append(errs, errors.New("retrieve.fts_language is required"))
	}
	switch c.Ingest.SecretsMode {
	case "", "redact", "skip", "fail":
	default:
		errs = append(errs, fmt.Errorf("ingest.secrets_mode must be redact, skip, or fail"))
	}
	for i, sk := range c.Auth.ScopedKeys {
		if strings.TrimSpace(sk.Key) == "" {
			errs = append(errs, fmt.Errorf("auth.scoped_keys[%d].key is required", i))
		}
		if len(sk.Scopes) == 0 {
			errs = append(errs, fmt.Errorf("auth.scoped_keys[%d].scopes is required", i))
		}
		for _, sc := range sk.Scopes {
			switch sc {
			case "read", "ingest", "admin":
			default:
				errs = append(errs, fmt.Errorf("auth.scoped_keys[%d] has unknown scope %q", i, sc))
			}
		}
	}
	if c.Auth.Enabled && len(c.Auth.Keys) == 0 && len(c.Auth.ScopedKeys) == 0 {
		errs = append(errs, errors.New("auth.enabled requires auth.keys or auth.scoped_keys"))
	}
	return errors.Join(errs...)
}

// HasScope reports whether scopes include want. Admin includes every scope.
func HasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if s == "admin" || s == want {
			return true
		}
	}
	return false
}

// Fingerprint identifies the active embedding space.
func (c Config) Fingerprint() string {
	return fmt.Sprintf("%s|%s|%d", c.Embed.Provider, c.Embed.Model, c.Embed.Dim)
}

// Redacted returns a copy safe to print.
func (c Config) Redacted() Config {
	out := c
	if out.Embed.APIKey != "" {
		out.Embed.APIKey = "***"
	}
	if out.Chat.APIKey != "" {
		out.Chat.APIKey = "***"
	}
	if len(out.Auth.Keys) > 0 {
		keys := make([]string, len(out.Auth.Keys))
		for i := range keys {
			keys[i] = "***"
		}
		out.Auth.Keys = keys
	}
	if len(out.Auth.ScopedKeys) > 0 {
		scoped := make([]ScopedKey, len(out.Auth.ScopedKeys))
		for i, sk := range out.Auth.ScopedKeys {
			scoped[i] = ScopedKey{Key: "***", Scopes: append([]string(nil), sk.Scopes...)}
		}
		out.Auth.ScopedKeys = scoped
	}
	out.Database.URL = redactDatabaseURL(out.Database.URL)
	return out
}

func redactDatabaseURL(raw string) string {
	if raw == "" {
		return raw
	}
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return "***"
	}
	at := strings.LastIndex(rest, "@")
	if at < 0 {
		return raw
	}
	userinfo := rest[:at]
	host := rest[at+1:]
	user, _, hasPass := strings.Cut(userinfo, ":")
	if !hasPass {
		return raw
	}
	return scheme + "://" + user + ":***@" + host
}

const starterYAML = `# Cairn starter configuration. Secrets belong in environment variables.
server:
  addr: "127.0.0.1:8080"
database:
  url: postgres://cairn:cairn@localhost:5433/cairn?sslmode=disable
embed:
  provider: fake
  model: fake-embed
  dim: 384
chat:
  provider: fake
  model: fake-chat
retrieve:
  top_k: 5
  rrf_k: 60
  fts_language: simple
chunk:
  max_tokens: 256
  overlap: 32
`

// WriteStarter writes cairn.yaml if it does not already exist.
func WriteStarter(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	return os.WriteFile(path, []byte(starterYAML), 0o600)
}
