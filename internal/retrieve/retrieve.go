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
	Text         string
	Embedding    []float32
	Fingerprint  string
	TopK         int
	RRFK         int
	FTSLanguage  string
	DisableFTS   bool
	DisableVec   bool
	EFSearch     int
	Diversity    int
	TokenBudget  int
	Shuffle      bool
	VectorWeight float64
	FTSWeight    float64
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
	fused := RRFWeighted(q.RRFK, []WeightedList{
		{Weight: weightOrOne(q.VectorWeight), Hits: vec},
		{Weight: weightOrOne(q.FTSWeight), Hits: fts},
	})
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

// WeightedList is one ranked list and its RRF weight.
type WeightedList struct {
	Weight float64
	Hits   []store.Chunk
}

// RRFWeighted fuses ranked lists with optional per-list weights.
func RRFWeighted(k int, lists []WeightedList) []store.Chunk {
	raw := make([][]store.Chunk, 0, len(lists))
	weights := make([]float64, 0, len(lists))
	for _, list := range lists {
		raw = append(raw, list.Hits)
		weights = append(weights, weightOrOne(list.Weight))
	}
	return rrfWeighted(k, raw, weights)
}

func weightOrOne(w float64) float64 {
	if w <= 0 {
		return 1
	}
	return w
}

func rrfK(k int, lists ...[]store.Chunk) []store.Chunk {
	weights := make([]float64, len(lists))
	for i := range weights {
		weights[i] = 1
	}
	return rrfWeighted(k, lists, weights)
}

func rrfWeighted(k int, lists [][]store.Chunk, weights []float64) []store.Chunk {
	if k <= 0 {
		k = 60
	}
	type agg struct {
		chunk store.Chunk
		score float64
	}
	byID := map[string]*agg{}
	order := []string{}
	for i, list := range lists {
		w := 1.0
		if i < len(weights) {
			w = weightOrOne(weights[i])
		}
		for rank, c := range list {
			id := c.ID.String()
			a, ok := byID[id]
			if !ok {
				cp := c
				a = &agg{chunk: cp}
				byID[id] = a
				order = append(order, id)
			}
			a.score += w / float64(k+rank+1)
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

// ExpandParents replaces each hit's text with the rest of its heading section, keeping the original citation span.
func ExpandParents(ctx context.Context, st *store.Store, hits []store.Chunk) ([]store.Chunk, error) {
	out := make([]store.Chunk, 0, len(hits))
	for _, h := range hits {
		sibs, err := st.ListChunksByDocument(ctx, h.DocumentID)
		if err != nil {
			return nil, err
		}
		section := headingSection(h, sibs)
		if len(section) <= 1 {
			out = append(out, h)
			continue
		}
		var b strings.Builder
		tokens := 0
		for _, s := range section {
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

func headingSection(hit store.Chunk, sibs []store.Chunk) []store.Chunk {
	if hit.HeadingAnchor == "" && len(hit.HeadingTrail) == 0 {
		return []store.Chunk{hit}
	}
	var out []store.Chunk
	for _, s := range sibs {
		if sameHeading(hit, s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return []store.Chunk{hit}
	}
	return out
}

func sameHeading(a, b store.Chunk) bool {
	if a.HeadingAnchor != "" || b.HeadingAnchor != "" {
		return a.HeadingAnchor == b.HeadingAnchor
	}
	return strings.Join(a.HeadingTrail, "\x00") == strings.Join(b.HeadingTrail, "\x00")
}

// AddSiblingCandidates appends other chunks from documents already retrieved.
// Heading rank can then promote a better section from a file that already matched.
func AddSiblingCandidates(ctx context.Context, st *store.Store, hits []store.Chunk) ([]store.Chunk, error) {
	seen := map[string]struct{}{}
	docs := map[string]struct{}{}
	out := append([]store.Chunk(nil), hits...)
	for _, h := range hits {
		seen[h.ID.String()] = struct{}{}
		docs[h.DocumentID.String()] = struct{}{}
	}
	for _, h := range hits {
		if _, ok := docs[h.DocumentID.String()]; !ok {
			continue
		}
		delete(docs, h.DocumentID.String())
		sibs, err := st.ListChunksByDocument(ctx, h.DocumentID)
		if err != nil {
			return nil, err
		}
		base := h.Score
		for _, other := range hits {
			if other.DocumentID == h.DocumentID && other.Score > base {
				base = other.Score
			}
		}
		if base <= 0 {
			base = 0.001
		}
		for _, s := range sibs {
			if _, ok := seen[s.ID.String()]; ok {
				continue
			}
			seen[s.ID.String()] = struct{}{}
			s.Score = base
			if s.Source == "" {
				s.Source = "sibling"
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// RankHeadings promotes better heading and body overlap inside each retrieved document.
// Document order from fusion is preserved so a weak section match cannot jump the ranking.
// Query-token IDF is counted per document so sibling expansion cannot flatten a rare term.
func RankHeadings(question string, hits []store.Chunk) []store.Chunk {
	if len(hits) < 2 {
		return hits
	}
	order := make([]string, 0)
	byDoc := map[string][]store.Chunk{}
	for _, h := range hits {
		id := h.DocumentID.String()
		if _, ok := byDoc[id]; !ok {
			order = append(order, id)
		}
		byDoc[id] = append(byDoc[id], h)
	}
	qtok := contentTokenSet(question)
	ids := queryIdentifiers(question)
	df := tokenDocFreq(qtok, hits)
	out := make([]store.Chunk, 0, len(hits))
	for _, id := range order {
		cs := byDoc[id]
		sort.SliceStable(cs, func(i, j int) bool {
			si := sectionScore(qtok, df, cs[i]) + identifierBonus(ids, cs[i])
			sj := sectionScore(qtok, df, cs[j]) + identifierBonus(ids, cs[j])
			if si != sj {
				return si > sj
			}
			return cs[i].Score > cs[j].Score
		})
		out = append(out, cs...)
	}
	return out
}

func sectionScore(qtok map[string]struct{}, df map[string]int, h store.Chunk) float64 {
	return headingIDF(qtok, df, h) + textIDF(qtok, df, h)
}

// PreferFactChunks keeps heading order and, within each heading, moves the
// chunk whose body best matches query identifiers and tokens to the front.
// Table sections can then pack the asked row instead of the heading line.
func PreferFactChunks(question string, hits []store.Chunk) []store.Chunk {
	if len(hits) < 2 {
		return hits
	}
	qtok := contentTokenSet(question)
	ids := queryIdentifiers(question)
	best := map[string]int{}
	score := map[int]int{}
	for i, h := range hits {
		key := h.DocumentID.String() + "\x00" + h.HeadingAnchor
		if h.HeadingAnchor == "" {
			key = h.DocumentID.String() + "\x00" + strings.Join(h.HeadingTrail, "\x00")
		}
		s := factScore(qtok, ids, h)
		score[i] = s
		if prev, ok := best[key]; !ok || s > score[prev] {
			best[key] = i
		}
	}
	out := make([]store.Chunk, 0, len(hits))
	seenHead := map[string]struct{}{}
	for _, h := range hits {
		key := h.DocumentID.String() + "\x00" + h.HeadingAnchor
		if h.HeadingAnchor == "" {
			key = h.DocumentID.String() + "\x00" + strings.Join(h.HeadingTrail, "\x00")
		}
		if _, ok := seenHead[key]; ok {
			continue
		}
		seenHead[key] = struct{}{}
		pick := best[key]
		out = append(out, hits[pick])
		for j, other := range hits {
			if j == pick {
				continue
			}
			otherKey := other.DocumentID.String() + "\x00" + other.HeadingAnchor
			if other.HeadingAnchor == "" {
				otherKey = other.DocumentID.String() + "\x00" + strings.Join(other.HeadingTrail, "\x00")
			}
			if otherKey != key {
				continue
			}
			out = append(out, other)
		}
	}
	return out
}

func factScore(qtok map[string]struct{}, ids []string, h store.Chunk) int {
	hay := contentTokenSet(h.Text)
	score := 0
	for _, id := range ids {
		if identifierInText(h.Text, id) {
			score += 5
		}
	}
	for t := range qtok {
		if _, ok := hay[t]; !ok {
			continue
		}
		score++
	}
	return score
}

func queryIdentifiers(question string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(term string) {
		term = strings.Trim(term, ".,;:()[]{}\"'`?!")
		if len(term) < 2 {
			return
		}
		key := strings.ToLower(term)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, term)
	}
	for _, raw := range strings.Fields(question) {
		tok := strings.Trim(raw, ".,;:()[]{}\"'`?!")
		if tok == "" {
			continue
		}
		camel := false
		letters, upper := 0, 0
		runes := []rune(tok)
		for i, r := range runes {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				letters++
			}
			if r >= 'A' && r <= 'Z' {
				upper++
				if i > 0 {
					camel = true
				}
			}
		}
		allCaps := letters >= 2 && upper == letters
		if camel || allCaps || strings.ContainsAny(tok, "0123456789_.") || strings.HasPrefix(tok, "--") {
			add(tok)
			if strings.Contains(tok, ".") {
				for _, part := range strings.Split(tok, ".") {
					add(part)
				}
			}
		}
	}
	return out
}

func identifierBonus(ids []string, h store.Chunk) float64 {
	if len(ids) == 0 {
		return 0
	}
	hay := strings.Join(h.HeadingTrail, " ") + " " + h.HeadingAnchor + " " + h.Text
	var bonus float64
	for _, id := range ids {
		if identifierInText(hay, id) {
			bonus += 2
		}
	}
	return bonus
}

func identifierInText(hay, id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return false
	}
	hayLower := strings.ToLower(hay)
	if len(id) >= 4 && strings.Contains(hayLower, id) {
		return true
	}
	for _, tok := range splitIdentTokens(hayLower) {
		if tok == id {
			return true
		}
		if digitsOnly(id) && versionToken(tok, id) {
			return true
		}
	}
	return false
}

func splitIdentTokens(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		out = append(out, b.String())
		b.Reset()
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func versionToken(tok, digits string) bool {
	if !strings.HasSuffix(tok, digits) || len(tok) <= len(digits) {
		return false
	}
	prefix := tok[:len(tok)-len(digits)]
	for _, r := range prefix {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// PromoteIdentifierDocuments moves documents that contain an asked identifier
// ahead of documents that only share ordinary query words. Heading order inside
// each document stays intact so SelectDocuments can still keep the matching row.
func PromoteIdentifierDocuments(question string, hits []store.Chunk) []store.Chunk {
	ids := queryIdentifiers(question)
	if len(ids) == 0 || len(hits) < 2 {
		return hits
	}
	order := make([]string, 0)
	byDoc := map[string][]store.Chunk{}
	score := map[string]float64{}
	for _, h := range hits {
		id := h.DocumentID.String()
		if _, ok := byDoc[id]; !ok {
			order = append(order, id)
		}
		byDoc[id] = append(byDoc[id], h)
		if b := identifierBonus(ids, h); b > score[id] {
			score[id] = b
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		return score[order[i]] > score[order[j]]
	})
	out := make([]store.Chunk, 0, len(hits))
	for _, id := range order {
		out = append(out, byDoc[id]...)
	}
	return out
}

// SelectDocuments builds a top-k list across documents. It takes one heading
// from each document first, then a second heading if slots remain. When the
// candidate list already has at least topK documents, one slot is reserved for
// the second heading of the top-ranked document so a near-miss section is not
// dropped solely to add another file.
func SelectDocuments(hits []store.Chunk, topK, perDoc int) []store.Chunk {
	if perDoc <= 0 {
		perDoc = 2
	}
	if topK <= 0 {
		topK = len(hits)
	}
	order := make([]string, 0)
	byDoc := map[string][]store.Chunk{}
	seenText := map[string]struct{}{}
	seenHead := map[string]struct{}{}
	for _, h := range hits {
		norm := strings.Join(strings.Fields(strings.ToLower(h.Text)), " ")
		if _, ok := seenText[norm]; ok {
			continue
		}
		seenText[norm] = struct{}{}
		id := h.DocumentID.String()
		if h.HeadingAnchor != "" {
			hk := id + "#" + h.HeadingAnchor
			if _, ok := seenHead[hk]; ok {
				continue
			}
			seenHead[hk] = struct{}{}
		}
		if _, ok := byDoc[id]; !ok {
			order = append(order, id)
		}
		if len(byDoc[id]) >= perDoc {
			continue
		}
		byDoc[id] = append(byDoc[id], h)
	}
	firstN := topK
	if topK >= 4 && len(order) >= topK {
		firstN = topK - 1
	}
	out := make([]store.Chunk, 0, topK)
	add := func(h store.Chunk) bool {
		out = append(out, h)
		return len(out) >= topK
	}
	for i, id := range order {
		if i >= firstN {
			break
		}
		cs := byDoc[id]
		if len(cs) == 0 {
			continue
		}
		if add(cs[0]) {
			return out
		}
	}
	if perDoc > 1 {
		for _, id := range order {
			cs := byDoc[id]
			if len(cs) < 2 {
				continue
			}
			if add(cs[1]) {
				return out
			}
		}
	}
	for i, id := range order {
		if i < firstN {
			continue
		}
		cs := byDoc[id]
		if len(cs) == 0 {
			continue
		}
		if add(cs[0]) {
			return out
		}
	}
	return out
}

// ExpandQuery appends distinctive heading and identifier terms from retrieved
// hits. The extra terms come from the corpus, not from a fixed synonym table.
func ExpandQuery(question string, hits []store.Chunk) string {
	question = strings.TrimSpace(question)
	if question == "" || len(hits) == 0 {
		return question
	}
	if len(hits) > 12 {
		hits = hits[:12]
	}
	qtok := contentTokenSet(question)
	freq := map[string]int{}
	df := map[string]int{}
	for _, h := range hits {
		seen := map[string]struct{}{}
		add := func(tok string) {
			if tok == "" {
				return
			}
			if _, skip := qtok[tok]; skip {
				return
			}
			freq[tok]++
			if _, ok := seen[tok]; !ok {
				seen[tok] = struct{}{}
				df[tok]++
			}
		}
		for tok := range contentTokenSet(strings.Join(h.HeadingTrail, " ") + " " + h.HeadingAnchor) {
			add(tok)
		}
		for tok := range identifierTokens(h.Text) {
			add(tok)
		}
	}
	type scored struct {
		term  string
		score float64
	}
	cands := make([]scored, 0, len(freq))
	for term, n := range freq {
		cands = append(cands, scored{term: term, score: float64(n) / float64(1+df[term])})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].term < cands[j].term
	})
	if len(cands) > 6 {
		cands = cands[:6]
	}
	if len(cands) == 0 {
		return question
	}
	terms := make([]string, 0, len(cands))
	for _, c := range cands {
		terms = append(terms, c.term)
	}
	sort.Strings(terms)
	return question + " " + strings.Join(terms, " ")
}

func identifierTokens(s string) map[string]struct{} {
	out := map[string]struct{}{}
	for tok := range contentTokenSet(s) {
		if strings.ContainsAny(tok, "0123456789_") || len(tok) >= 8 {
			out[tok] = struct{}{}
		}
	}
	return out
}

func tokenDocFreq(qtok map[string]struct{}, hits []store.Chunk) map[string]int {
	df := map[string]int{}
	seen := map[string]struct{}{}
	for _, h := range hits {
		hay := contentTokenSet(strings.Join(h.HeadingTrail, " ") + " " + h.HeadingAnchor + " " + h.Text)
		id := h.DocumentID.String()
		for t := range qtok {
			if _, ok := hay[t]; !ok {
				continue
			}
			key := id + "\x00" + t
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			df[t]++
		}
	}
	return df
}

func headingIDF(qtok map[string]struct{}, df map[string]int, h store.Chunk) float64 {
	return idfOverlap(qtok, df, contentTokenSet(strings.Join(h.HeadingTrail, " ")+" "+h.HeadingAnchor))
}

func textIDF(qtok map[string]struct{}, df map[string]int, h store.Chunk) float64 {
	return idfOverlap(qtok, df, contentTokenSet(h.Text))
}

func idfOverlap(qtok map[string]struct{}, df map[string]int, hay map[string]struct{}) float64 {
	terms := make([]string, 0, len(qtok))
	for t := range qtok {
		terms = append(terms, t)
	}
	sort.Strings(terms)
	var score float64
	for _, t := range terms {
		if _, ok := hay[t]; !ok {
			continue
		}
		score += 1 / float64(1+df[t])
	}
	return score
}

func contentTokenSet(s string) map[string]struct{} {
	m := map[string]struct{}{}
	var b strings.Builder
	runes := []rune(strings.ToLower(s))
	flush := func() {
		if b.Len() == 0 {
			return
		}
		w := stemContent(b.String())
		b.Reset()
		if len(w) < 2 {
			return
		}
		switch w {
		case "the", "and", "for", "with", "that", "this", "from", "what", "when", "does", "how", "are", "was":
			return
		}
		m[w] = struct{}{}
	}
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
			continue
		}
		if r == '-' && b.Len() == 0 && i+1 < len(runes) && runes[i+1] == '-' {
			flag := []rune{'-', '-'}
			i += 2
			for i < len(runes) {
				n := runes[i]
				if (n >= 'a' && n <= 'z') || (n >= '0' && n <= '9') || n == '-' {
					flag = append(flag, n)
					i++
					continue
				}
				break
			}
			i--
			name := strings.TrimLeft(string(flag), "-")
			if name != "" {
				m[string(flag)] = struct{}{}
				b.WriteString(name)
				flush()
			}
			continue
		}
		if r == '.' && b.Len() > 0 && i+1 < len(runes) && runes[i+1] >= '0' && runes[i+1] <= '9' {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return m
}

func stemContent(w string) string {
	switch {
	case strings.HasSuffix(w, "ing") && len(w) > 5:
		return strings.TrimSuffix(w, "ing")
	case strings.HasSuffix(w, "ed") && len(w) > 4:
		return strings.TrimSuffix(w, "ed")
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && len(w) > 4:
		return strings.TrimSuffix(w, "s")
	default:
		return w
	}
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

// ShuffleHits reorders hits for the degraded-retriever gate demo.
func ShuffleHits(hits []store.Chunk) []store.Chunk {
	return shuffle(hits)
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
// When the question names an identifier such as MaxTxSize, FTS searches that
// identifier so common words like "app" and "version" cannot bury the matching row.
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
	ids := ftsIdentifiers(q)
	if len(ids) == 0 {
		return strings.Join(terms, " | ")
	}
	return strings.Join(ids, " | ")
}

func ftsIdentifiers(q string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, raw := range queryIdentifiers(q) {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || digitsOnly(id) || allCapsToken(raw) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func allCapsToken(s string) bool {
	letters := 0
	for _, r := range s {
		if r >= 'a' && r <= 'z' {
			return false
		}
		if r >= 'A' && r <= 'Z' {
			letters++
		}
	}
	return letters >= 2
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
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
