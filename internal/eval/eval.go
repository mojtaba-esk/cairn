// Package eval loads golden sets, scores retrieval quality, and gates CI.
package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/chunk"
	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/store"
)

// ArtifactVersion is the run.json schema version.
const ArtifactVersion = 1

// Dataset is a golden set.
type Dataset struct {
	Version  int            `yaml:"version"`
	Name     string         `yaml:"name"`
	Corpus   string         `yaml:"corpus"`
	Defaults DatasetDefault `yaml:"defaults"`
	Cases    []Case         `yaml:"cases"`
}

// DatasetDefault holds per-set defaults.
type DatasetDefault struct {
	TopK int `yaml:"top_k"`
}

// Case is one eval question.
type Case struct {
	ID         string   `yaml:"id"`
	Question   string   `yaml:"question"`
	Answerable bool     `yaml:"answerable"`
	Expect     Expect   `yaml:"expect"`
	Tags       []string `yaml:"tags"`
	Reviewed   *bool    `yaml:"reviewed,omitempty"`
	Reviewer   string   `yaml:"reviewer,omitempty"`
}

// IsReviewed reports whether a case may count in gates. Missing reviewed means legacy reviewed.
func (c Case) IsReviewed() bool {
	return c.Reviewed == nil || *c.Reviewed
}

// ReviewedOnly returns a copy that keeps only reviewed cases.
func (ds Dataset) ReviewedOnly() Dataset {
	out := ds
	out.Cases = nil
	for _, c := range ds.Cases {
		if c.IsReviewed() {
			out.Cases = append(out.Cases, c)
		}
	}
	return out
}

// Expect holds deterministic checks.
type Expect struct {
	Sources           []string `yaml:"sources"`
	SupportingSources []string `yaml:"supporting_sources"`
	MustContain       []string `yaml:"must_contain"`
	MustNotContain    []string `yaml:"must_not_contain"`
	AnswerFacts       []string `yaml:"answer_facts"`
}

// LoadDataset reads a YAML golden set.
func LoadDataset(path string) (Dataset, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Dataset{}, err
	}
	var ds Dataset
	if err := yaml.Load(b, &ds, yaml.WithKnownFields()); err != nil {
		return Dataset{}, err
	}
	if ds.Version != 1 {
		return Dataset{}, fmt.Errorf("unsupported dataset version %d", ds.Version)
	}
	return ds, nil
}

// CaseResult is one scored case.
type CaseResult struct {
	ID         string              `json:"id"`
	Question   string              `json:"question"`
	Answerable bool                `json:"answerable"`
	Abstained  bool                `json:"abstained"`
	Answer     string              `json:"answer"`
	Hits       []HitSnap           `json:"hits"`
	Citations  []generate.Citation `json:"citations"`
	Metrics    map[string]float64  `json:"metrics"`
	LatencyMS  int64               `json:"latency_ms"`
	Pass       bool                `json:"pass"`
}

// HitSnap is a retrieved chunk snapshot.
type HitSnap struct {
	Path   string  `json:"path"`
	Anchor string  `json:"anchor"`
	Score  float64 `json:"score"`
	Text   string  `json:"text,omitempty"`
}

// Run is a schema-versioned eval artifact.
type Run struct {
	Version     int                `json:"version"`
	Dataset     string             `json:"dataset"`
	Fingerprint map[string]string  `json:"fingerprint"`
	Metrics     map[string]float64 `json:"metrics"`
	Cases       []CaseResult       `json:"cases"`
	CreatedAt   time.Time          `json:"created_at"`
}

// Runner executes a dataset against an App.
type Runner struct {
	App *app.App
}

// Execute runs every reviewed case. Unreviewed synthesized cases never count.
func (r Runner) Execute(ctx context.Context, ds Dataset) (Run, error) {
	ds = ds.ReviewedOnly()
	run := Run{
		Version:   ArtifactVersion,
		Dataset:   ds.Name,
		CreatedAt: time.Now().UTC(),
		Fingerprint: map[string]string{
			"embed":          r.App.Embed.Fingerprint(),
			"chunk_max":      fmt.Sprintf("%d", r.App.Cfg.Chunk.MaxTokens),
			"top_k":          fmt.Sprintf("%d", r.App.Cfg.Retrieve.TopK),
			"rrf_k":          fmt.Sprintf("%d", r.App.Cfg.Retrieve.RRFK),
			"prompt_version": generate.PromptVersion,
			"chat_model":     r.App.Cfg.Chat.Model,
		},
		Metrics: map[string]float64{},
	}
	k := ds.Defaults.TopK
	if k <= 0 {
		k = r.App.Cfg.Retrieve.TopK
	}
	if appK := r.App.Cfg.Retrieve.TopK; appK > 0 && (k <= 0 || appK < k) {
		k = appK
	}
	var sums = map[string]float64{}
	var lats []float64
	for _, c := range ds.Cases {
		start := time.Now()
		cr, err := r.runCase(ctx, c, k)
		if err != nil {
			return Run{}, fmt.Errorf("case %s: %w", c.ID, err)
		}
		cr.LatencyMS = time.Since(start).Milliseconds()
		lats = append(lats, float64(cr.LatencyMS))
		for name, v := range cr.Metrics {
			sums[name] += v
		}
		run.Cases = append(run.Cases, cr)
	}
	n := float64(len(ds.Cases))
	if n == 0 {
		return run, nil
	}
	for name, v := range sums {
		run.Metrics[name] = v / n
	}
	if v, ok := run.Metrics["hit_at_k"]; ok {
		run.Metrics["hit_at_5"] = v
	}
	if v, ok := run.Metrics["ndcg_at_k"]; ok {
		run.Metrics["ndcg_at_5"] = v
	}
	if v, ok := run.Metrics["recall_at_k"]; ok {
		run.Metrics["recall_at_5"] = v
	}
	run.Metrics["latency_p50_ms"] = percentile(lats, 50)
	run.Metrics["latency_p95_ms"] = percentile(lats, 95)
	return run, nil
}

func (r Runner) runCase(ctx context.Context, c Case, k int) (CaseResult, error) {
	saved := r.App.Cfg.Retrieve.TopK
	r.App.Cfg.Retrieve.TopK = k
	defer func() { r.App.Cfg.Retrieve.TopK = saved }()

	ask, err := r.App.Ask(ctx, c.Question)
	if err != nil {
		return CaseResult{
			ID:         c.ID,
			Question:   c.Question,
			Answerable: c.Answerable,
			Answer:     err.Error(),
			Metrics: map[string]float64{
				"hit_at_k": 0, "recall_at_k": 0, "mrr": 0, "ndcg_at_k": 0,
				"file_hit_at_k": 0, "citation_validity": 0, "citation_presence": 0, "citation_correctness": 0,
				"supporting_citation": 0, "must_contain": 0, "must_not_contain": 0, "answer_fact": 0,
				"abstention_accuracy": 0, "product_pass": 0,
			},
			Pass: false,
		}, nil
	}
	cr := CaseResult{
		ID:         c.ID,
		Question:   c.Question,
		Answerable: c.Answerable,
		Abstained:  ask.Abstained,
		Answer:     ask.Answer,
		Citations:  ask.Citations,
		Metrics:    map[string]float64{},
	}
	for _, h := range ask.Hits {
		cr.Hits = append(cr.Hits, HitSnap{Path: h.Path, Anchor: h.HeadingAnchor, Score: h.Score})
	}
	rel := relevantRanks(c.Expect.Sources, ask.Hits)
	if c.Answerable && len(c.Expect.Sources) > 0 {
		cr.Metrics["hit_at_k"] = hitAtK(rel, k)
		cr.Metrics["recall_at_k"] = recallAtK(rel, len(c.Expect.Sources), k)
		cr.Metrics["mrr"] = mrr(rel)
		cr.Metrics["ndcg_at_k"] = ndcg(rel, k)
		cr.Metrics["file_hit_at_k"] = fileHitAtK(c.Expect.Sources, ask.Hits, k)
	} else {
		cr.Metrics["hit_at_k"] = 1
		cr.Metrics["recall_at_k"] = 1
		cr.Metrics["mrr"] = 1
		cr.Metrics["ndcg_at_k"] = 1
		cr.Metrics["file_hit_at_k"] = 1
	}
	cr.Metrics["citation_validity"] = 1
	if ask.InvalidCitations {
		cr.Metrics["citation_validity"] = 0
	}
	cr.Metrics["citation_presence"] = 0
	if ask.Abstained || len(ask.Citations) > 0 {
		cr.Metrics["citation_presence"] = 1
	}
	if c.Answerable {
		cr.Metrics["citation_correctness"] = citationCorrect(ask.Citations, c.Expect.Sources)
	} else {
		cr.Metrics["citation_correctness"] = 1
	}
	cr.Metrics["must_contain"] = stringChecks(ask.Answer, c.Expect.MustContain, true)
	cr.Metrics["must_not_contain"] = stringChecks(ask.Answer, c.Expect.MustNotContain, false)
	facts := c.Expect.AnswerFacts
	if len(facts) == 0 {
		facts = c.Expect.MustContain
	}
	cr.Metrics["answer_fact"] = stringChecks(ask.Answer, facts, true)
	support := append([]string{}, c.Expect.Sources...)
	support = append(support, c.Expect.SupportingSources...)
	if c.Answerable {
		cr.Metrics["supporting_citation"] = citationSupport(ask.Citations, support)
	} else {
		cr.Metrics["supporting_citation"] = 1
	}
	cr.Metrics["abstention_accuracy"] = 0
	if c.Answerable && !ask.Abstained {
		cr.Metrics["abstention_accuracy"] = 1
	}
	if !c.Answerable && ask.Abstained {
		cr.Metrics["abstention_accuracy"] = 1
	}
	if r.App.Cfg.Eval.JudgeEnabled && r.App.Chat != nil && !ask.Abstained {
		var ctxs strings.Builder
		for _, h := range ask.Hits {
			ctxs.WriteString(h.Text)
			ctxs.WriteByte('\n')
		}
		if scores, err := Judge(ctx, r.App.Chat, filepath.Join(r.App.Cfg.Eval.CassetteDir, "judge"), c.Question, ask.Answer, ctxs.String()); err == nil {
			cr.Metrics["faithfulness"] = scores.Faithfulness
			cr.Metrics["answer_relevance"] = scores.AnswerRelevance
		}
	}
	cr.Pass = cr.Metrics["hit_at_k"] == 1 || !c.Answerable
	if c.Answerable && cr.Metrics["abstention_accuracy"] == 0 {
		cr.Pass = false
	}
	if !c.Answerable && cr.Metrics["abstention_accuracy"] == 0 {
		cr.Pass = false
	}
	cr.Metrics["product_pass"] = 0
	if !c.Answerable && ask.Abstained {
		cr.Metrics["product_pass"] = 1
	}
	if c.Answerable && !ask.Abstained && cr.Metrics["answer_fact"] == 1 && cr.Metrics["supporting_citation"] == 1 && cr.Metrics["must_not_contain"] == 1 {
		cr.Metrics["product_pass"] = 1
	}
	return cr, nil
}

func relevantRanks(expect []string, hits []store.Chunk) []int {
	var ranks []int
	for i, h := range hits {
		if matchSource(expect, h) {
			ranks = append(ranks, i+1)
		}
	}
	return ranks
}

func fileHitAtK(expect []string, hits []store.Chunk, k int) float64 {
	if k <= 0 || k > len(hits) {
		k = len(hits)
	}
	for i := 0; i < k; i++ {
		if matchPath(expect, hits[i].Path) {
			return 1
		}
	}
	return 0
}

func matchPath(expect []string, hitPath string) bool {
	hitPath = filepath.ToSlash(hitPath)
	for _, e := range expect {
		path, _, _ := strings.Cut(e, "#")
		if pathMatch(filepath.ToSlash(path), hitPath) {
			return true
		}
	}
	return false
}

func matchSource(expect []string, h store.Chunk) bool {
	hitPath := filepath.ToSlash(h.Path)
	for _, e := range expect {
		path, anchor, _ := strings.Cut(e, "#")
		if !pathMatch(filepath.ToSlash(path), hitPath) {
			continue
		}
		if anchor == "" || anchor == h.HeadingAnchor || chunk.Slug(anchor) == h.HeadingAnchor {
			return true
		}
	}
	return false
}

// pathMatch accepts an exact path, or a directory-boundary suffix when the
// longer path contains a slash. A golden README.md therefore matches only
// README.md, while runbooks/payments-db.md still matches a hit stored as
// payments-db.md.
func pathMatch(expect, hit string) bool {
	if expect == "" || hit == "" {
		return expect == hit
	}
	if expect == hit {
		return true
	}
	if strings.Contains(expect, "/") && strings.HasSuffix(hit, "/"+expect) {
		return true
	}
	if strings.HasSuffix(expect, "/"+hit) {
		return true
	}
	return false
}

func hitAtK(ranks []int, k int) float64 {
	for _, r := range ranks {
		if r <= k {
			return 1
		}
	}
	return 0
}

func recallAtK(ranks []int, expected, k int) float64 {
	if expected == 0 {
		return 1
	}
	n := 0
	for _, r := range ranks {
		if r <= k {
			n++
		}
	}
	if n > expected {
		n = expected
	}
	return float64(n) / float64(expected)
}

func mrr(ranks []int) float64 {
	if len(ranks) == 0 {
		return 0
	}
	best := ranks[0]
	for _, r := range ranks[1:] {
		if r < best {
			best = r
		}
	}
	return 1 / float64(best)
}

func ndcg(ranks []int, k int) float64 {
	var dcg float64
	for _, r := range ranks {
		if r <= k {
			dcg += 1 / math.Log2(float64(r)+1)
		}
	}
	ideal := 0.0
	n := len(ranks)
	if n > k {
		n = k
	}
	if n == 0 && dcg == 0 {
		return 0
	}
	for i := 1; i <= n; i++ {
		ideal += 1 / math.Log2(float64(i)+1)
	}
	if ideal == 0 {
		return 0
	}
	return dcg / ideal
}

func citationCorrect(cites []generate.Citation, expect []string) float64 {
	if len(cites) == 0 {
		return 0
	}
	ok := 0
	for _, c := range cites {
		if citationMatches(c, expect) {
			ok++
		}
	}
	return float64(ok) / float64(len(cites))
}

// citationSupport is 1 when any citation matches a reviewed heading, or a
// reviewed file listed without an anchor.
func citationSupport(cites []generate.Citation, expect []string) float64 {
	if len(expect) == 0 {
		if len(cites) > 0 {
			return 1
		}
		return 0
	}
	for _, c := range cites {
		if citationMatches(c, expect) {
			return 1
		}
	}
	return 0
}

func citationMatches(c generate.Citation, expect []string) bool {
	h := store.Chunk{Path: c.Path, HeadingAnchor: ""}
	if len(c.Heading) > 0 {
		h.HeadingAnchor = chunk.Slug(c.Heading[len(c.Heading)-1])
	}
	return matchSource(expect, h)
}

func stringChecks(answer string, needles []string, mustContain bool) float64 {
	if len(needles) == 0 {
		return 1
	}
	ok := 0
	for _, n := range needles {
		matched := strings.Contains(answer, n)
		if re, err := regexp.Compile(n); err == nil {
			matched = re.MatchString(answer)
		}
		if mustContain && matched {
			ok++
		}
		if !mustContain && !matched {
			ok++
		}
	}
	return float64(ok) / float64(len(needles))
}

func percentile(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	cp := append([]float64(nil), v...)
	sort.Float64s(cp)
	idx := int(math.Ceil(p/100*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

// WriteRun writes run.json.
func WriteRun(path string, run Run) error {
	b, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepathDir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, b, 0o644)
}

func filepathDir(path string) string {
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return ""
	}
	return path[:i]
}

// ReadRun loads run.json.
func ReadRun(path string) (Run, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Run{}, err
	}
	var run Run
	if err := json.Unmarshal(b, &run); err != nil {
		return Run{}, err
	}
	return run, nil
}
