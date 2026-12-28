package generate

import (
	"context"
	"strings"
	"unicode"

	"github.com/mojtaba-esk/cairn/internal/provider"
)

const rewriteSystem = `Rewrite the user question as a short search query for technical documentation.
Keep names, flags, identifiers, and numbers from the question.
Do not answer the question.
Return only the rewritten query.`

// RewriteQuery asks the chat model for a retrieval query. On any failure it returns the original question.
func RewriteQuery(ctx context.Context, chat provider.Chat, question string) string {
	question = strings.TrimSpace(question)
	if chat == nil || question == "" {
		return question
	}
	ch, err := chat.Generate(ctx, provider.ChatRequest{
		System:      rewriteSystem,
		User:        question,
		Temperature: 0,
		MaxTokens:   64,
	})
	if err != nil {
		return question
	}
	text, _, err := provider.Collect(ctx, ch)
	if err != nil {
		return question
	}
	text = cleanRewrite(text)
	if text == "" {
		return question
	}
	return text
}

func cleanRewrite(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"'`")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = strings.TrimPrefix(s, "Query:")
	s = strings.TrimPrefix(s, "query:")
	s = strings.TrimSpace(s)
	if s == "" || looksLikeAbstain(s) {
		return ""
	}
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
		}
	}
	if letters < 3 {
		return ""
	}
	return s
}

func looksLikeAbstain(s string) bool {
	a := strings.ToLower(s)
	return strings.Contains(a, "don't know") || strings.Contains(a, "do not know")
}
