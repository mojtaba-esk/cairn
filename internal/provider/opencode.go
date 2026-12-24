package provider

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// OpenCodeConsoleBase is the OpenAI-compatible Console Models endpoint.
const OpenCodeConsoleBase = "https://opencode.ai/inference/openai/v1"

// OpenCodeGoBase is the OpenAI-compatible OpenCode Go endpoint.
const OpenCodeGoBase = "https://opencode.ai/inference/go/openai/v1"

// NewOpenCodeChat talks to OpenCode Console or Go through Chat Completions.
// Console translates each text model onto that API. Go also needs a stable
// x-opencode-session header; Console uses the same header for prompt caching.
func NewOpenCodeChat(base, apiKey, model string, timeout time.Duration) OpenAIChat {
	if base == "" {
		base = OpenCodeConsoleBase
	}
	h := newHTTP("opencode", base, apiKey, timeout)
	h.headers = map[string]string{"x-opencode-session": newOpenCodeSession()}
	return OpenAIChat{http: h, Model: model}
}

func newOpenCodeSession() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return "ses_" + hex.EncodeToString(b[:])
}
