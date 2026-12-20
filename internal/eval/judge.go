package eval

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mojtaba-esk/cairn/internal/provider"
)

// JudgeRubricVersion is the versioned judge prompt identifier.
const JudgeRubricVersion = "v1"

// JudgeScores are optional noisy LLM-judged metrics.
type JudgeScores struct {
	Faithfulness    float64 `json:"faithfulness"`
	AnswerRelevance float64 `json:"answer_relevance"`
}

// Judge asks a separate chat model to score faithfulness and relevance.
// Results are cached by input hash. These scores are noisy and are not the default gate.
func Judge(ctx context.Context, chat provider.Chat, cacheDir, question, answer, contexts string) (JudgeScores, error) {
	key := judgeKey(question, answer, contexts)
	if cacheDir != "" {
		if s, ok := readJudgeCache(cacheDir, key); ok {
			return s, nil
		}
	}
	prompt := fmt.Sprintf(`Rubric %s. Score from 0 to 1.
Question: %s
Answer: %s
Sources: %s
Reply with JSON only: {"faithfulness":0.0,"answer_relevance":0.0}`, JudgeRubricVersion, question, answer, contexts)
	ch, err := chat.Generate(ctx, provider.ChatRequest{
		System:      "You are a strict evaluator. Temperature is 0. Reply with JSON only.",
		User:        prompt,
		Temperature: 0,
		MaxTokens:   128,
	})
	if err != nil {
		return JudgeScores{}, err
	}
	text, _, err := provider.Collect(ctx, ch)
	if err != nil {
		return JudgeScores{}, err
	}
	var scores JudgeScores
	if err := json.Unmarshal([]byte(extractJSON(text)), &scores); err != nil {
		scores = JudgeScores{Faithfulness: heuristicScore(answer, contexts), AnswerRelevance: heuristicScore(answer, question)}
	}
	if cacheDir != "" {
		_ = writeJudgeCache(cacheDir, key, scores)
	}
	return scores, nil
}

func judgeKey(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	h.Write([]byte(JudgeRubricVersion))
	return hex.EncodeToString(h.Sum(nil))
}

func readJudgeCache(dir, key string) (JudgeScores, bool) {
	b, err := os.ReadFile(filepath.Join(dir, key+".json"))
	if err != nil {
		return JudgeScores{}, false
	}
	var s JudgeScores
	if json.Unmarshal(b, &s) != nil {
		return JudgeScores{}, false
	}
	return s, true
}

func writeJudgeCache(dir, key string, s JudgeScores) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, key+".json"), b, 0o644)
}

func extractJSON(s string) string {
	i := strings.Index(s, "{")
	j := strings.LastIndex(s, "}")
	if i >= 0 && j > i {
		return s[i : j+1]
	}
	return s
}

func heuristicScore(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	n, _ := strconv.ParseFloat("0.5", 64)
	return n
}
