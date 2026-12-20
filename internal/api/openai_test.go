package api

import "testing"

func TestLastUserText(t *testing.T) {
	t.Parallel()
	msgs := []struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	}{
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "ignored"},
		{Role: "user", Content: "How do I fail over the payments database?"},
	}
	if got := lastUserText(msgs); got != "How do I fail over the payments database?" {
		t.Fatalf("got %q", got)
	}
}
