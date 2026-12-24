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

func TestEnvOverride(t *testing.T) {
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
	t.Setenv("CAIRN_EMBED_DIM", "not-a-number")
	if _, err := Load(""); err == nil {
		t.Fatal("expected invalid CAIRN_EMBED_DIM to fail validation")
	}
}

func TestProviderKeyFallback(t *testing.T) {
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
