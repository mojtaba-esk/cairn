package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitNonInteractiveProviders(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"fake", "ollama", "openai", "anthropic"} {
		dir := t.TempDir()
		path := filepath.Join(dir, "cairn.yaml")
		if err := Init(InitOptions{Path: path, Provider: p, NonInteractive: true}); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if p == "anthropic" {
			if cfg.Chat.Provider != "anthropic" {
				t.Fatalf("%+v", cfg.Chat)
			}
			continue
		}
		if p != "anthropic" && cfg.Embed.Provider != p {
			t.Fatalf("%s embed %s", p, cfg.Embed.Provider)
		}
	}
}

func TestInitRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cairn.yaml")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Init(InitOptions{Path: path, Provider: "fake", NonInteractive: true})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("got %v", err)
	}
}
