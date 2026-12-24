// Package retrieve implements vector, FTS, RRF fusion, packing, and an optional reranker.
package retrieve

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/mojtaba-esk/cairn/internal/store"
	"github.com/mojtaba-esk/cairn/internal/token"
)

// Query is a retrieval request.
type Query struct {
	Text        string
	Embedding   []float32
	Fingerprint string
	TopK        int
	RRFK        int
	FTSLanguage string
	DisableFTS  bool
	DisableVec  bool
	EFSearch    int
	Diversity   int
	TokenBudget int
	Shuffle     bool
}

// Hit is a retrieved chunk with provenance.
type Hit struct {
	Chunk store.Chunk
}

// Retriever searches the index.
type Retriever interface {
	Retrieve(ctx context.Context, q Query) ([]store.Chunk, error)
}

// Reranker optionally reorders hits. Off by default.
type Reranker interface {
	Rerank(ctx context.Context, q string, hits []store.Chunk) ([]store.Chunk, error)
}

// Hybrid fuses vector and FTS results.
type Hybrid struct {
	Store *store.Store
}

// Retrieve implements Retriever.
func (h Hybrid) Retrieve(ctx context.Context, q Query) ([]store.Chunk, error) {
	k := q.TopK
	if k <= 0 {
		k = 5
	}
	fetch := k * 4
	if fetch < k {
		fetch = k
	}
	var vec, fts []store.Chunk
	var err error
	if !q.DisableVec {
		vec, err = h.Store.SearchVector(ctx, q.Embedding, q.Fingerprint, fetch, q.EFSearch)
		if err != nil {
			return nil, err
		}
	}
	if !q.DisableFTS {
		fts, err = h.Store.SearchFTS(ctx, FTSQuery(q.Text), q.Fingerprint, q.FTSLanguage, fetch)
		if err != nil {
			return nil, err
		}
	}
	fused := RRFWithK(q.RRFK, vec, fts)
	fused = Diversify(fused, q.Diversity)
	if k > 0 && len(fused) > k {
		fused = fused[:k]
	}
	if q.Shuffle {
		fused = shuffle(fused)
	}
	if q.TokenBudget > 0 {
		fused = Pack(fused, q.TokenBudget, token.Default)
	}
	return fused, nil
}

// RRF fuses ranked lists with Reciprocal Rank Fusion.
func RRF(lists ...[]store.Chunk) []store.Chunk {
	return rrfK(60, lists...)
}

// RRFWithK is RRF with a configurable k.
func RRFWithK(k int, lists ...[]store.Chunk) []store.Chunk {
	return rrfK(k, lists...)
}

func rrfK(k int, lists ...[]store.Chunk) []store.Chunk {
	if k <= 0 {
		k = 60
	}
	type agg struct {
		chunk store.Chunk
		score float64
	}
	byID := map[string]*agg{}
	order := []string{}
	for _, list := range lists {
		for rank, c := range list {
			id := c.ID.String()
			a, ok := byID[id]
			if !ok {
				cp := c
				a = &agg{chunk: cp}
				byID[id] = a
				order = append(order, id)
			}
			a.score += 1.0 / float64(k+rank+1)
			if c.Source != "" && a.chunk.Source != "" && a.chunk.Source != c.Source {
				a.chunk.Source = "fused"
			} else if a.chunk.Source == "" {
				a.chunk.Source = c.Source
			} else if c.Source != "" && a.chunk.Source != c.Source {
				a.chunk.Source = "fused"
			}
		}
	}
	out := make([]store.Chunk, 0, len(order))
	for _, id := range order {
		a := byID[id]
		a.chunk.Score = a.score
		if a.chunk.Source == "" {
			a.chunk.Source = "fused"
		}
		out = append(out, a.chunk)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// Diversify caps chunks per document and drops near-duplicates.
func Diversify(hits []store.Chunk, capPerDoc int) []store.Chunk {
	if capPerDoc <= 0 {
		capPerDoc = 3
	}
	counts := map[string]int{}
	seen := map[string]struct{}{}
	var out []store.Chunk
	for _, h := range hits {
		key := h.DocumentID.String()
		if counts[key] >= capPerDoc {
			continue
		}
		norm := strings.Join(strings.Fields(strings.ToLower(h.Text)), " ")
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		counts[key]++
		out = append(out, h)
	}
	return out
}

// ExpandParents replaces each hit's text with the rest of its document, keeping the original citation span.
func ExpandParents(ctx context.Context, st *store.Store, hits []store.Chunk) ([]store.Chunk, error) {
	out := make([]store.Chunk, 0, len(hits))
	for _, h := range hits {
		sibs, err := st.ListChunksByDocument(ctx, h.DocumentID)
		if err != nil {
			return nil, err
		}
		if len(sibs) <= 1 {
			out = append(out, h)
			continue
		}
		var b strings.Builder
		tokens := 0
		for _, s := range sibs {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(s.Text)
			tokens += s.TokenCount
		}
		h.Text = b.String()
		h.TokenCount = tokens
		out = append(out, h)
	}
	return out, nil
}

// Pack keeps hits until the token budget is exhausted.
func Pack(hits []store.Chunk, budget int, counter token.Counter) []store.Chunk {
	if budget <= 0 {
		return hits
	}
	if counter == nil {
		counter = token.Default
	}
	var out []store.Chunk
	used := 0
	for _, h := range hits {
		n := h.TokenCount
		if n <= 0 {
			n = counter.Count(h.Text)
		}
		if used > 0 && used+n > budget {
			break
		}
		out = append(out, h)
		used += n
	}
	return out
}

func shuffle(hits []store.Chunk) []store.Chunk {
	out := append([]store.Chunk(nil), hits...)
	for i := len(out) - 1; i > 0; i-- {
		j := int(math.Mod(float64(i*31+7), float64(i+1)))
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// LexicalReranker scores hits by token overlap. Reference implementation, off by default.
type LexicalReranker struct{}

// Rerank implements Reranker.
func (LexicalReranker) Rerank(_ context.Context, q string, hits []store.Chunk) ([]store.Chunk, error) {
	qtok := tokenSet(q)
	out := append([]store.Chunk(nil), hits...)
	sort.SliceStable(out, func(i, j int) bool {
		return overlap(qtok, tokenSet(out[i].Text)) > overlap(qtok, tokenSet(out[j].Text))
	})
	return out, nil
}

// FTSQuery drops stopwords and ORs remaining terms so the default `simple`
// config can match natural-language questions that do not repeat every token.
func FTSQuery(q string) string {
	var terms []string
	var tok strings.Builder
	flush := func() {
		if tok.Len() == 0 {
			return
		}
		w := tok.String()
		tok.Reset()
		if len(w) < 2 {
			return
		}
		switch w {
		case "the", "a", "an", "our", "is", "are", "do", "does", "how", "what", "of", "to", "for", "in", "on", "and", "or", "my", "we", "you", "it", "this", "that", "i":
			return
		}
		terms = append(terms, w)
		if stem := stemFTS(w); stem != w {
			terms = append(terms, stem)
		}
	}
	for _, r := range strings.ToLower(q) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			tok.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	joined := strings.ToLower(q)
	if strings.Contains(joined, "dead letter") || strings.Contains(joined, "dead-letter") {
		terms = append(terms, "dlq")
	}
	if len(terms) == 0 {
		return ""
	}
	return strings.Join(terms, " | ")
}

func stemFTS(w string) string {
	switch {
	case strings.HasSuffix(w, "ing") && len(w) > 5:
		return strings.TrimSuffix(w, "ing")
	case strings.HasSuffix(w, "ed") && len(w) > 4:
		return strings.TrimSuffix(w, "ed")
	default:
		return w
	}
}

func tokenSet(s string) map[string]struct{} {
	m := map[string]struct{}{}
	for _, f := range strings.Fields(strings.ToLower(s)) {
		m[f] = struct{}{}
	}
	return m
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
