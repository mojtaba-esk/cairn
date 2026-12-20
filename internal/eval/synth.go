package eval

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/mojtaba-esk/cairn/internal/chunk"
	"github.com/mojtaba-esk/cairn/internal/provider"
)

// SynthesizeCandidates builds unreviewed cases from markdown headings in corpus.
// This deterministic path is the CI default. Candidates never count until reviewed.
func SynthesizeCandidates(corpus string, limit int) (Dataset, error) {
	return synthesize(corpus, limit, nil)
}

// SynthesizeLLM asks a chat model for one question per heading section.
// Failures fall back to the heading heuristic for that section.
func SynthesizeLLM(ctx context.Context, chat provider.Chat, corpus string, limit int) (Dataset, error) {
	if chat == nil {
		return Dataset{}, fmt.Errorf("llm synthesize requires a chat provider")
	}
	return synthesize(corpus, limit, func(path, heading, passage string) (string, error) {
		return askSynthQuestion(ctx, chat, path, heading, passage)
	})
}

func synthesize(corpus string, limit int, ask func(path, heading, passage string) (string, error)) (Dataset, error) {
	if limit <= 0 {
		limit = 20
	}
	ds := Dataset{Version: 1, Name: "synthesized-candidates", Corpus: corpus}
	falseVal := false
	err := filepath.WalkDir(corpus, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(path), ".md") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(corpus, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		sections := headingSections(string(body))
		for _, sec := range sections {
			q := "What does " + rel + " say about " + sec.Heading + "?"
			if ask != nil {
				if got, aerr := ask(rel, sec.Heading, sec.Passage); aerr == nil && usableQuestion(got) {
					q = got
				}
			}
			id := "synth-" + sanitizeID(strings.TrimSuffix(rel, filepath.Ext(rel))) + "-" + sec.Anchor
			ds.Cases = append(ds.Cases, Case{
				ID:         id,
				Question:   q,
				Answerable: true,
				Expect:     Expect{Sources: []string{rel + "#" + sec.Anchor}},
				Tags:       []string{"synthesized"},
				Reviewed:   &falseVal,
			})
			if len(ds.Cases) >= limit {
				return filepath.SkipAll
			}
		}
		return nil
	})
	return ds, err
}

type headingSection struct {
	Heading string
	Anchor  string
	Passage string
}

func headingSections(body string) []headingSection {
	lines := strings.Split(body, "\n")
	var out []headingSection
	var cur *headingSection
	var buf []string
	flush := func() {
		if cur == nil {
			return
		}
		cur.Passage = strings.TrimSpace(strings.Join(buf, "\n"))
		out = append(out, *cur)
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			flush()
			heading := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			cur = &headingSection{Heading: heading, Anchor: chunk.Slug(heading)}
			buf = []string{line}
			continue
		}
		if cur != nil {
			buf = append(buf, line)
		}
	}
	flush()
	return out
}

func askSynthQuestion(ctx context.Context, chat provider.Chat, path, heading, passage string) (string, error) {
	prompt := fmt.Sprintf("Write one factual question that can be answered only from this source passage. Reply with the question only.\nFile: %s\nHeading: %s\nPassage:\n%s", path, heading, passage)
	ch, err := chat.Generate(ctx, provider.ChatRequest{
		System:      "You write evaluation questions for a documentation assistant. Do not answer the question.",
		User:        prompt,
		Temperature: 0,
		MaxTokens:   80,
	})
	if err != nil {
		return "", err
	}
	text, _, err := provider.Collect(ctx, ch)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(text), nil
}

func usableQuestion(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(strings.ToLower(s), "i don't know") {
		return false
	}
	return strings.Contains(s, "?") || len(s) > 12
}

func sanitizeID(s string) string {
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, " ", "-")
	return s
}

// SourcePassage returns the cited heading section for review, or the file prefix.
func SourcePassage(corpus string, c Case) (string, error) {
	if len(c.Expect.Sources) == 0 {
		return "", nil
	}
	path, anchor, _ := strings.Cut(c.Expect.Sources[0], "#")
	full := path
	if corpus != "" && !filepath.IsAbs(path) {
		full = filepath.Join(corpus, path)
	}
	body, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	if anchor == "" {
		text := string(body)
		if len(text) > 800 {
			text = text[:800]
		}
		return text, nil
	}
	for _, sec := range headingSections(string(body)) {
		if sec.Anchor == anchor || chunk.Slug(anchor) == sec.Anchor {
			return sec.Passage, nil
		}
	}
	return string(body), nil
}

// WriteDataset writes a golden set.
func WriteDataset(path string, ds Dataset) error {
	b, err := yaml.Dump(ds)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, b, 0o644)
}

// UnreviewedCount reports cases that must not enter a gate.
func (ds Dataset) UnreviewedCount() int {
	n := 0
	for _, c := range ds.Cases {
		if !c.IsReviewed() {
			n++
		}
	}
	return n
}
