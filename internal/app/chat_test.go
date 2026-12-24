package app

import (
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
