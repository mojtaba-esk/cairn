package provider

import (
	"context"
	"hash/fnv"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// FakeEmbedder is a deterministic hashed bag-of-tokens embedder.
// Shared tokens produce similar vectors so retrieval tests work offline.
type FakeEmbedder struct {
	Dim   int
	Model string
}

// Fingerprint implements Embedder.
func (f FakeEmbedder) Fingerprint() string {
	model := f.Model
	if model == "" {
		model = "fake-embed"
	}
	dim := f.Dim
	if dim == 0 {
		dim = 384
	}
	return Fingerprint("fake", model, dim)
}

// Embed implements Embedder.
func (f FakeEmbedder) Embed(_ context.Context, inputs []string) ([][]float32, error) {
	dim := f.Dim
	if dim == 0 {
		dim = 384
	}
	out := make([][]float32, len(inputs))
	for i, in := range inputs {
		out[i] = hashEmbed(in, dim)
	}
	return out, nil
}

func hashEmbed(text string, dim int) []float32 {
	vec := make([]float32, dim)
	for _, tok := range tokenize(text) {
		h := fnv.New32a()
		_, _ = h.Write([]byte(tok))
		v := h.Sum32()
		idx := int(v % uint32(dim))
		sign := float32(1)
		if v&1 == 1 {
			sign = -1
		}
		vec[idx] += sign
	}
	var norm float64
	for _, x := range vec {
		norm += float64(x) * float64(x)
	}
	if norm == 0 {
		vec[0] = 1
		return vec
	}
	inv := float32(1 / math.Sqrt(norm))
	for i := range vec {
		vec[i] *= inv
	}
	return vec
}

func tokenize(s string) []string {
	s = strings.ToLower(s)
	var tok []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			tok = append(tok, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return tok
}

// FakeChat returns a deterministic cited answer from the user prompt.
type FakeChat struct{}

// Generate implements Chat.
func (FakeChat) Generate(ctx context.Context, req ChatRequest) (<-chan Token, error) {
	ch := make(chan Token, 2)
	go func() {
		defer close(ch)
		answer := fakeAnswer(req)
		select {
		case <-ctx.Done():
			ch <- Token{Err: ctx.Err()}
		case ch <- Token{Text: answer}:
			ch <- Token{Done: true, Usage: Usage{PromptTokens: 32, CompletionTokens: 16}}
		}
	}()
	return ch, nil
}

func fakeAnswer(req ChatRequest) string {
	sources := extractSources(req.User)
	if len(sources) == 0 {
		return "I don't know based on the indexed sources."
	}
	best := 0
	bestScore := -1
	qtok := tokenSet(expandQuery(extractQuestion(req.User)))
	for i, src := range sources {
		score := overlap(qtok, tokenSet(src.heading+" "+src.text))
		if score > bestScore {
			bestScore = score
			best = i
		}
	}
	return strings.TrimSpace(sources[best].text) + " [" + strconv.Itoa(best+1) + "]"
}

func expandQuery(q string) string {
	l := strings.ToLower(q)
	if strings.Contains(l, "dead letter") || strings.Contains(l, "dead-letter") {
		return q + " dlq"
	}
	return q
}

func extractQuestion(prompt string) string {
	const marker = "Question:\n"
	start := strings.Index(prompt, marker)
	if start < 0 {
		return prompt
	}
	rest := prompt[start+len(marker):]
	if end := strings.Index(rest, "\n\nSources:"); end >= 0 {
		return rest[:end]
	}
	return rest
}

func tokenSet(s string) map[string]struct{} {
	m := map[string]struct{}{}
	for _, t := range tokenize(s) {
		m[t] = struct{}{}
		if stem := stemToken(t); stem != t {
			m[stem] = struct{}{}
		}
	}
	return m
}

func stemToken(w string) string {
	switch {
	case strings.HasSuffix(w, "ing") && len(w) > 5:
		return strings.TrimSuffix(w, "ing")
	case strings.HasSuffix(w, "ed") && len(w) > 4:
		return strings.TrimSuffix(w, "ed")
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && len(w) > 3:
		return strings.TrimSuffix(w, "s")
	default:
		return w
	}
}

func overlap(a, b map[string]struct{}) int {
	n := 0
	for k := range a {
		if _, ok := b[k]; ok {
			n++
		}
	}
	return n
}

type fakeSource struct {
	path    string
	heading string
	text    string
}

func extractSources(prompt string) []fakeSource {
	var out []fakeSource
	rest := prompt
	for {
		start := strings.Index(rest, "<<<SOURCE ")
		if start < 0 {
			break
		}
		rest = rest[start:]
		nl := strings.Index(rest, "\n")
		if nl < 0 {
			break
		}
		header := rest[:nl]
		rest = rest[nl+1:]
		end := strings.Index(rest, "\n<<<END SOURCE>>>")
		if end < 0 {
			break
		}
		out = append(out, fakeSource{path: sourceField(header, "path"), heading: sourceField(header, "heading"), text: rest[:end]})
		rest = rest[end+len("\n<<<END SOURCE>>>"):]
	}
	return out
}

func sourceField(header, name string) string {
	key := name + `="`
	i := strings.Index(header, key)
	if i < 0 {
		return ""
	}
	rest := header[i+len(key):]
	j := strings.Index(rest, `"`)
	if j < 0 {
		return rest
	}
	return rest[:j]
}
