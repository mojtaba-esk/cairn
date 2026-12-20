package eval

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

// Interval is a bootstrap confidence interval.
type Interval struct {
	Metric string  `json:"metric"`
	Mean   float64 `json:"mean"`
	Low    float64 `json:"low"`
	High   float64 `json:"high"`
	N      int     `json:"n"`
}

// BootstrapMean estimates a percentile bootstrap CI for the mean of values.
func BootstrapMean(metric string, values []float64, samples int, seed int64) Interval {
	n := len(values)
	out := Interval{Metric: metric, N: n}
	if n == 0 {
		return out
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	out.Mean = sum / float64(n)
	if samples <= 0 {
		samples = 1000
	}
	rng := rand.New(rand.NewSource(seed))
	means := make([]float64, samples)
	for i := 0; i < samples; i++ {
		var s float64
		for j := 0; j < n; j++ {
			s += values[rng.Intn(n)]
		}
		means[i] = s / float64(n)
	}
	sort.Float64s(means)
	out.Low = percentile(means, 2.5)
	out.High = percentile(means, 97.5)
	return out
}

// CaseMetricValues extracts one metric from each case.
func CaseMetricValues(run Run, metric string) []float64 {
	var out []float64
	for _, c := range run.Cases {
		if v, ok := c.Metrics[metric]; ok {
			out = append(out, v)
		}
	}
	return out
}

// WarnSmallSample returns a warning when n is below the usual floor.
func WarnSmallSample(n, min int) string {
	if min <= 0 {
		min = 30
	}
	if n < min {
		return fmt.Sprintf("sample size %d is below %d; treat percentages as noisy", n, min)
	}
	return ""
}

// TagBreakdown averages metrics per tag. Cases without tags go to "untagged".
func TagBreakdown(ds Dataset, run Run) map[string]map[string]float64 {
	byID := map[string]Case{}
	for _, c := range ds.Cases {
		byID[c.ID] = c
	}
	sums := map[string]map[string]float64{}
	counts := map[string]int{}
	for _, cr := range run.Cases {
		tags := []string{"untagged"}
		if c, ok := byID[cr.ID]; ok && len(c.Tags) > 0 {
			tags = c.Tags
		}
		for _, tag := range tags {
			if sums[tag] == nil {
				sums[tag] = map[string]float64{}
			}
			counts[tag]++
			for k, v := range cr.Metrics {
				sums[tag][k] += v
			}
		}
	}
	out := map[string]map[string]float64{}
	for tag, m := range sums {
		out[tag] = map[string]float64{}
		n := float64(counts[tag])
		for k, v := range m {
			out[tag][k] = v / n
		}
		out[tag]["n"] = n
	}
	return out
}

// Flip is one case whose pass bit changed.
type Flip struct {
	ID       string `json:"id"`
	FromPass bool   `json:"from_pass"`
	ToPass   bool   `json:"to_pass"`
}

// PairedFlips lists cases that changed pass/fail between two runs.
func PairedFlips(base, head Run) []Flip {
	prev := map[string]bool{}
	for _, c := range base.Cases {
		prev[c.ID] = c.Pass
	}
	var out []Flip
	for _, c := range head.Cases {
		if was, ok := prev[c.ID]; ok && was != c.Pass {
			out = append(out, Flip{ID: c.ID, FromPass: was, ToPass: c.Pass})
		}
	}
	return out
}

// CohenKappa computes agreement between two binary label slices.
func CohenKappa(a, b []bool) (float64, error) {
	if len(a) == 0 || len(a) != len(b) {
		return 0, fmt.Errorf("kappa requires equal non-empty label slices")
	}
	n := float64(len(a))
	var agree, aTrue, bTrue float64
	for i := range a {
		if a[i] == b[i] {
			agree++
		}
		if a[i] {
			aTrue++
		}
		if b[i] {
			bTrue++
		}
	}
	po := agree / n
	pa := aTrue / n
	pb := bTrue / n
	pe := pa*pb + (1-pa)*(1-pb)
	if math.Abs(1-pe) < 1e-12 {
		return 1, nil
	}
	return (po - pe) / (1 - pe), nil
}

// ExplainFailure describes a failed case for humans.
func ExplainFailure(c CaseResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "case %s\nquestion: %s\nabstained: %v\n", c.ID, c.Question, c.Abstained)
	fmt.Fprintf(&b, "metrics: %v\n", c.Metrics)
	fmt.Fprintf(&b, "answer: %s\n", c.Answer)
	fmt.Fprintf(&b, "hits:\n")
	for i, h := range c.Hits {
		fmt.Fprintf(&b, "  %d. %s#%s score=%.4f\n", i+1, h.Path, h.Anchor, h.Score)
	}
	switch {
	case c.Answerable && c.Abstained:
		b.WriteString("likely category: abstention\n")
	case c.Answerable && c.Metrics["hit_at_k"] < 1:
		b.WriteString("likely category: miss\n")
	case c.Answerable && c.Metrics["mrr"] < 1 && c.Metrics["hit_at_k"] == 1:
		b.WriteString("likely category: rank\n")
	case c.Answerable && c.Metrics["must_contain"] < 1:
		b.WriteString("likely category: generation\n")
	case !c.Answerable && !c.Abstained:
		b.WriteString("likely category: abstention\n")
	default:
		b.WriteString("likely category: unknown\n")
	}
	return b.String()
}
