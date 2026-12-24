package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestPublicAskError(t *testing.T) {
	t.Parallel()
	if got := publicAskError(context.Canceled); got != "canceled" {
		t.Fatalf("canceled: %q", got)
	}
	if got := publicAskError(context.DeadlineExceeded); got != "The model did not respond in time. Stop and try again, or check the selected chat provider." {
		t.Fatalf("deadline: %q", got)
	}
	if got := publicAskError(fmt.Errorf("ollama request failed: Timeout")); !stringsContainsTimeout(got) {
		t.Fatalf("timeout wrap: %q", got)
	}
	if got := publicAskError(fmt.Errorf("opencode api key missing: set CAIRN_CHAT_API_KEY or OPENCODE_API_KEY")); !strings.Contains(got, "api key missing") {
		t.Fatalf("missing key: %q", got)
	}
	if got := publicAskError(fmt.Errorf("embedding fingerprint mismatch: indexed chunks use a different model; run cairn reindex")); got != "embedding fingerprint mismatch: run cairn reindex" {
		t.Fatalf("fingerprint: %q", got)
	}
}

func stringsContainsTimeout(s string) bool {
	return s == "The model did not respond in time. Stop and try again, or check the selected chat provider."
}
