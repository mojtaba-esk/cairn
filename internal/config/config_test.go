package config

import (
	"os"
	"path/filepath"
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

func TestRedacted(t *testing.T) {
	t.Parallel()
	cfg := Default()
	cfg.Embed.APIKey = "secret"
	cfg.Auth.Keys = []string{"k"}
	r := cfg.Redacted()
	if r.Embed.APIKey != "***" || r.Auth.Keys[0] != "***" {
		t.Fatalf("not redacted: %+v", r)
	}
}
