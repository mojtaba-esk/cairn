package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultValid(t *testing.T) {
	t.Parallel()
	if err := Default().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadKeepsRetrieveDefaults(t *testing.T) {
	isolateLoadEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "cairn.yaml")
	if err := os.WriteFile(path, []byte("retrieve:\n  top_k: 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Retrieve.CandidateK != 20 || !cfg.Retrieve.HeadingRank || cfg.Retrieve.Rewrite || !cfg.Retrieve.Expand {
		t.Fatalf("retrieve defaults: %+v", cfg.Retrieve)
	}
	if cfg.Retrieve.VectorWeight != 1 || cfg.Retrieve.FTSWeight != 0.75 {
		t.Fatalf("rrf weights: %+v", cfg.Retrieve)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "cairn.yaml")
	if err := os.WriteFile(path, []byte("not_a_field: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected unknown field error")
	}
}

func TestDimCap(t *testing.T) {
	t.Parallel()
	cfg := Default()
	cfg.Embed.Dim = 3072
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected dim cap error")
	}
}

func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, key := range keys {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func isolateLoadEnv(t *testing.T) {
	t.Helper()
	unsetEnv(t,
		"CAIRN_CHAT_PROVIDER", "CAIRN_CHAT_MODEL", "CAIRN_CHAT_BASE_URL", "CAIRN_CHAT_API_KEY",
		"CAIRN_EMBED_PROVIDER", "CAIRN_EMBED_MODEL", "CAIRN_EMBED_BASE_URL", "CAIRN_EMBED_API_KEY", "CAIRN_EMBED_DIM",
		"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "OPENCODE_API_KEY",
	)
}

func TestEnvOverride(t *testing.T) {
	isolateLoadEnv(t)
	t.Setenv("CAIRN_EMBED_PROVIDER", "ollama")
	t.Setenv("CAIRN_EMBED_MODEL", "nomic-embed-text")
	t.Setenv("CAIRN_EMBED_DIM", "768")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Embed.Provider != "ollama" || cfg.Embed.Dim != 768 {
		t.Fatalf("override failed: %+v", cfg.Embed)
	}
}

func TestInvalidEmbedDimEnv(t *testing.T) {
	isolateLoadEnv(t)
	t.Setenv("CAIRN_EMBED_DIM", "not-a-number")
	if _, err := Load(""); err == nil {
		t.Fatal("expected invalid CAIRN_EMBED_DIM to fail validation")
	}
}

func TestProviderKeyFallback(t *testing.T) {
	isolateLoadEnv(t)
	t.Setenv("OPENCODE_API_KEY", "oc-test")
	t.Setenv("CAIRN_CHAT_PROVIDER", "opencode")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Chat.APIKey != "oc-test" {
		t.Fatalf("chat key fallback failed")
	}
}

func TestProviderKeyPrefersCairnEnv(t *testing.T) {
	isolateLoadEnv(t)
	t.Setenv("OPENCODE_API_KEY", "oc-test")
	t.Setenv("CAIRN_CHAT_API_KEY", "cairn-test")
	t.Setenv("CAIRN_CHAT_PROVIDER", "opencode")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Chat.APIKey != "cairn-test" {
		t.Fatalf("CAIRN_CHAT_API_KEY should win over provider fallback")
	}
}

func TestRedacted(t *testing.T) {
	t.Parallel()
	cfg := Default()
	cfg.Embed.APIKey = "secret"
	cfg.Auth.Keys = []string{"k"}
	cfg.Auth.ScopedKeys = []ScopedKey{{Key: "scoped", Scopes: []string{"read"}}}
	r := cfg.Redacted()
	if r.Embed.APIKey != "***" || r.Auth.Keys[0] != "***" || r.Auth.ScopedKeys[0].Key != "***" {
		t.Fatalf("not redacted: %+v", r)
	}
	if strings.Contains(r.Database.URL, "cairn:cairn@") || !strings.Contains(r.Database.URL, "cairn:***@") {
		t.Fatalf("database url not redacted: %s", r.Database.URL)
	}
}

func TestHasScope(t *testing.T) {
	t.Parallel()
	if !HasScope([]string{"admin"}, "ingest") {
		t.Fatal("admin should include ingest")
	}
	if HasScope([]string{"read"}, "ingest") {
		t.Fatal("read must not include ingest")
	}
}
