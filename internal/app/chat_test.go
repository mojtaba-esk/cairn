package app

import (
	"context"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/provider"
)

func TestChatForDefaultAndOverride(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	a := &App{Cfg: cfg, Chat: provider.FakeChat{}}
	chat, got, err := a.ChatFor(ChatChoice{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "fake" || got.Model != "fake-chat" {
		t.Fatalf("%+v", got)
	}
	_ = chat
	_, got, err = a.ChatFor(ChatChoice{Provider: "fake", Model: "fake-chat"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "fake-chat" {
		t.Fatalf("%+v", got)
	}
	if _, _, err := a.ChatFor(ChatChoice{Provider: "nope"}); err == nil {
		t.Fatal("expected unknown provider")
	}
	if _, _, err := a.ChatFor(ChatChoice{Provider: "fake", Model: "bad model"}); err == nil {
		t.Fatal("expected invalid model")
	}
}

func TestListChatMarksUnreachableOllamaNotReady(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Chat.Provider = "ollama"
	cfg.Chat.Model = "qwen3:8b"
	cfg.Chat.BaseURL = "http://127.0.0.1:1"
	a := &App{Cfg: cfg}
	cat := a.ListChat(context.Background())
	for _, p := range cat.Providers {
		if p.ID == "ollama" && p.Ready {
			t.Fatalf("ollama ready while unreachable: %+v", p)
		}
		if p.ID == "fake" && !p.Ready {
			t.Fatalf("fake should stay ready: %+v", p)
		}
	}
}
