// Package doctor checks that a Cairn process can reach its dependencies.
package doctor

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
)

// Check is one diagnostic result.
type Check struct {
	Name   string
	OK     bool
	Detail string
	Fix    string
}

// Report is the full doctor output.
type Report struct {
	Checks []Check
}

// Failed reports whether any check failed.
func (r Report) Failed() bool {
	for _, c := range r.Checks {
		if !c.OK {
			return true
		}
	}
	return false
}

// Run executes dependency checks for cfg.
func Run(ctx context.Context, cfg config.Config) Report {
	var r Report
	r.Checks = append(r.Checks, checkConfig(cfg))
	a, err := app.Open(ctx, cfg)
	if err != nil {
		r.Checks = append(r.Checks, Check{
			Name:   "postgres",
			Detail: err.Error(),
			Fix:    "start Postgres with pgvector: docker compose -f deploy/docker-compose.yml up -d postgres",
		})
		r.Checks = append(r.Checks, checkProvider(ctx, "embed", cfg.Embed)...)
		r.Checks = append(r.Checks, checkProvider(ctx, "chat", cfg.Chat)...)
		return r
	}
	defer a.Close()
	r.Checks = append(r.Checks, Check{Name: "postgres", OK: true, Detail: "reachable"})
	r.Checks = append(r.Checks, checkVector(ctx, a))
	r.Checks = append(r.Checks, checkMigrations(ctx, a))
	r.Checks = append(r.Checks, checkDim(ctx, a, cfg.Embed.Dim))
	r.Checks = append(r.Checks, checkProvider(ctx, "embed", cfg.Embed)...)
	r.Checks = append(r.Checks, checkProvider(ctx, "chat", cfg.Chat)...)
	return r
}

func checkConfig(cfg config.Config) Check {
	if err := cfg.Validate(); err != nil {
		return Check{Name: "config", Detail: err.Error(), Fix: "fix cairn.yaml or CAIRN_* environment variables"}
	}
	return Check{Name: "config", OK: true, Detail: "valid"}
}

func checkVector(ctx context.Context, a *app.App) Check {
	var version string
	err := a.Store.Pool().QueryRow(ctx, `SELECT extversion FROM pg_extension WHERE extname='vector'`).Scan(&version)
	if err != nil {
		return Check{Name: "pgvector", Detail: err.Error(), Fix: "use the pgvector/pgvector:pg16 image or CREATE EXTENSION vector"}
	}
	return Check{Name: "pgvector", OK: true, Detail: "extension version " + version}
}

func checkMigrations(ctx context.Context, a *app.App) Check {
	st, err := a.Store.MigrationStatus(ctx)
	if err != nil {
		return Check{Name: "migrations", Detail: err.Error(), Fix: "run cairn migrate up"}
	}
	return Check{Name: "migrations", OK: true, Detail: strings.Join(st, "; ")}
}

func checkDim(ctx context.Context, a *app.App, dim int) Check {
	if err := a.Store.EnsureDim(ctx, dim); err != nil {
		return Check{
			Name:   "embed_dim",
			Detail: err.Error(),
			Fix:    "cairn reindex && cairn ingest <path> after setting embed.dim to the model dimension",
		}
	}
	return Check{Name: "embed_dim", OK: true, Detail: fmt.Sprintf("dimension %d", dim)}
}

func checkProvider(ctx context.Context, role string, p config.ProviderConfig) []Check {
	name := role + "_provider"
	switch p.Provider {
	case "fake":
		return []Check{{Name: name, OK: true, Detail: "fake provider"}}
	case "ollama":
		base := p.BaseURL
		if base == "" {
			base = "http://127.0.0.1:11434"
		}
		return []Check{probe(ctx, name, strings.TrimRight(base, "/")+"/api/tags", "start Ollama and pull "+p.Model, nil)}
	case "openai":
		base := p.BaseURL
		if base == "" {
			base = "https://api.openai.com/v1"
		}
		return []Check{probe(ctx, name, strings.TrimRight(base, "/")+"/models", "set CAIRN_"+strings.ToUpper(role)+"_API_KEY or OPENAI_API_KEY and a reachable OpenAI-compatible base URL", bearer(p.APIKey))}
	case "opencode":
		if p.APIKey == "" {
			return []Check{{Name: name, Detail: "opencode api key missing", Fix: "set CAIRN_CHAT_API_KEY or OPENCODE_API_KEY"}}
		}
		base := p.BaseURL
		if base == "" {
			base = "https://opencode.ai/inference/openai/v1"
		}
		headers := bearer(p.APIKey)
		headers["x-opencode-session"] = "ses_cairn_doctor"
		return []Check{probe(ctx, name, strings.TrimRight(base, "/")+"/models", "check the OpenCode key, Console or Go base URL, and model access", headers)}
	case "anthropic":
		if p.APIKey == "" {
			return []Check{{Name: name, Detail: "anthropic api key missing", Fix: "set CAIRN_CHAT_API_KEY or ANTHROPIC_API_KEY"}}
		}
		base := p.BaseURL
		if base == "" {
			base = "https://api.anthropic.com"
		}
		return []Check{probe(ctx, name, strings.TrimRight(base, "/")+"/v1/models", "set a valid Anthropic key", map[string]string{
			"x-api-key":         p.APIKey,
			"anthropic-version": "2023-06-01",
		})}
	default:
		return []Check{{Name: name, Detail: "unknown provider " + p.Provider, Fix: "use fake, openai, ollama, anthropic, or opencode"}}
	}
}

func bearer(key string) map[string]string {
	if key == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + key}
}

func probe(ctx context.Context, name, url, fix string, headers map[string]string) Check {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Check{Name: name, Detail: err.Error(), Fix: fix}
	}
	req.Header.Set("User-Agent", "cairn")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return Check{Name: name, Detail: err.Error(), Fix: fix}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return Check{Name: name, Detail: fmt.Sprintf("%s returned %d", url, resp.StatusCode), Fix: fix}
	}
	return Check{Name: name, OK: true, Detail: "reachable"}
}

// Format renders a human-readable report.
func Format(r Report) string {
	var b strings.Builder
	for _, c := range r.Checks {
		status := "FAIL"
		if c.OK {
			status = "PASS"
		}
		fmt.Fprintf(&b, "%s %s: %s\n", status, c.Name, c.Detail)
		if !c.OK && c.Fix != "" {
			fmt.Fprintf(&b, "  fix: %s\n", c.Fix)
		}
	}
	return b.String()
}
