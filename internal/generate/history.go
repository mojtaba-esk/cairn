package generate

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	maxHistoryTurns = 12
	maxTurnRunes    = 4000
	maxAnswerRunes  = 800
)

// Turn is one prior chat message used to interpret a follow-up question.
type Turn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// NormalizeHistory keeps recent user/assistant turns and rejects unknown roles.
func NormalizeHistory(in []Turn) ([]Turn, error) {
	if len(in) > 32 {
		return nil, fmt.Errorf("history is too long")
	}
	out := make([]Turn, 0, len(in))
	for _, t := range in {
		role := strings.ToLower(strings.TrimSpace(t.Role))
		content := strings.TrimSpace(t.Content)
		if content == "" {
			continue
		}
		if role != "user" && role != "assistant" {
			return nil, fmt.Errorf("history role must be user or assistant")
		}
		out = append(out, Turn{Role: role, Content: clipRunes(content, maxTurnRunes)})
	}
	if len(out) > maxHistoryTurns {
		out = out[len(out)-maxHistoryTurns:]
	}
	return out, nil
}

// RetrievalQuery builds a search string that keeps the topic of earlier turns.
// Standalone questions stay unchanged so an unrelated follow-up can still abstain.
func RetrievalQuery(question string, history []Turn) string {
	question = strings.TrimSpace(question)
	if len(history) == 0 || !NeedsHistory(question) {
		return question
	}
	var users []string
	var lastAnswer string
	for _, t := range history {
		switch t.Role {
		case "user":
			users = append(users, t.Content)
		case "assistant":
			lastAnswer = t.Content
		}
	}
	if len(users) > 4 {
		users = users[len(users)-4:]
	}
	var b strings.Builder
	for _, u := range users {
		b.WriteString(u)
		b.WriteByte('\n')
	}
	if lastAnswer != "" {
		b.WriteString(clipRunes(lastAnswer, maxAnswerRunes))
		b.WriteByte('\n')
	}
	b.WriteString(question)
	return strings.TrimSpace(b.String())
}

// AbstainQuestion is the text used for coverage checks. Follow-ups use the
// retrieval query so pronouns and short questions are not dropped.
func AbstainQuestion(question string, history []Turn) string {
	if len(history) == 0 || !NeedsHistory(question) {
		return question
	}
	return RetrievalQuery(question, history)
}

// NeedsHistory reports whether a question is too dependent on earlier turns
// to retrieve well on its own.
func NeedsHistory(question string) bool {
	q := strings.ToLower(strings.TrimSpace(question))
	if q == "" {
		return false
	}
	padded := " " + q + " "
	for _, p := range []string{" it ", " that ", " this ", " they ", " them ", " those ", " its ", " their "} {
		if strings.Contains(padded, p) {
			return true
		}
	}
	for _, p := range []string{"and ", "what about", "how about", "why", "then ", "also "} {
		if strings.HasPrefix(q, p) {
			return true
		}
	}
	return len(contentTokens(question)) <= 2
}

func clipRunes(s string, n int) string {
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	i := 0
	for idx := range s {
		if i == n {
			return s[:idx]
		}
		i++
	}
	return s
}
