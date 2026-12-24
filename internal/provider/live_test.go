package provider

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveOpenCodeChat(t *testing.T) {
	if os.Getenv("CAIRN_LIVE_OPENCODE") == "" {
		t.Skip("set CAIRN_LIVE_OPENCODE and OPENCODE_API_KEY for a live OpenCode call")
	}
	key := os.Getenv("OPENCODE_API_KEY")
	if key == "" {
		key = os.Getenv("CAIRN_CHAT_API_KEY")
	}
	if key == "" {
		t.Fatal("missing OpenCode API key")
	}
	model := os.Getenv("CAIRN_CHAT_MODEL")
	if model == "" {
		model = "glm-5.3-flash"
	}
	base := os.Getenv("CAIRN_CHAT_BASE_URL")
	chat := NewOpenCodeChat(base, key, model, 45*time.Second)
	ch, err := chat.Generate(context.Background(), ChatRequest{
		System: "Reply with exactly the word pong.",
		User:   "ping",
	})
	if err != nil {
		t.Fatal(err)
	}
	text, _, err := Collect(context.Background(), ch)
	if err != nil {
		t.Fatal(err)
	}
	if text == "" {
		t.Fatal("empty live completion")
	}
	t.Logf("live completion chars=%d", len(text))
}
