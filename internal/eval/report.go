package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Report is a human-readable eval summary with bootstrap intervals.
func Report(ds Dataset, run Run, samples int, seed int64) string {
	var b strings.Builder
	if w := WarnSmallSample(len(run.Cases), 30); w != "" {
		fmt.Fprintf(&b, "WARNING: %s\n", w)
	}
	if n := ds.UnreviewedCount(); n > 0 {
		fmt.Fprintf(&b, "NOTE: %d unreviewed cases were excluded from this run\n", n)
	}
	fmt.Fprintf(&b, "dataset=%s cases=%d\n", run.Dataset, len(run.Cases))
	names := make([]string, 0, len(run.Metrics))
	for k := range run.Metrics {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(&b, "  %s=%.4f\n", name, run.Metrics[name])
		if strings.HasPrefix(name, "latency_") {
			continue
		}
		vals := CaseMetricValues(run, name)
		if len(vals) == 0 {
			continue
		}
		iv := BootstrapMean(name, vals, samples, seed)
		fmt.Fprintf(&b, "    ci95=[%.4f, %.4f] n=%d\n", iv.Low, iv.High, iv.N)
	}
	if tags := TagBreakdown(ds.ReviewedOnly(), run); len(tags) > 0 {
		b.WriteString("per-tag:\n")
		tagNames := make([]string, 0, len(tags))
		for t := range tags {
			tagNames = append(tagNames, t)
		}
		sort.Strings(tagNames)
		for _, t := range tagNames {
			fmt.Fprintf(&b, "  %s n=%.0f hit_at_k=%.3f mrr=%.3f must_contain=%.3f\n",
				t, tags[t]["n"], tags[t]["hit_at_k"], tags[t]["mrr"], tags[t]["must_contain"])
		}
	}
	failed := 0
	for _, c := range run.Cases {
		if !c.Pass {
			failed++
			b.WriteString(ExplainFailure(c))
		}
	}
	if failed == 0 {
		b.WriteString("failed cases: none\n")
	}
	return b.String()
}

// HistoryEntry is one stored run.
type HistoryEntry struct {
	Path      string             `json:"path"`
	Dataset   string             `json:"dataset"`
	CreatedAt time.Time          `json:"created_at"`
	Metrics   map[string]float64 `json:"metrics"`
	Cases     int                `json:"cases"`
}

// History lists run.json artifacts under dir.
func History(dir string) ([]HistoryEntry, error) {
	var out []HistoryEntry
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		run, rerr := ReadRun(path)
		if rerr != nil || run.Version == 0 {
			return nil
		}
		out = append(out, HistoryEntry{
			Path: path, Dataset: run.Dataset, CreatedAt: run.CreatedAt,
			Metrics: run.Metrics, Cases: len(run.Cases),
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, err
}

// Badge is a shields.io endpoint payload.
type Badge struct {
	SchemaVersion int    `json:"schemaVersion"`
	Label         string `json:"label"`
	Message       string `json:"message"`
	Color         string `json:"color"`
}

// BadgeFromRun builds a shields-compatible badge from gate status and hit@5.
func BadgeFromRun(run Run, code int) Badge {
	msg := fmt.Sprintf("hit@5 %.2f", run.Metrics["hit_at_5"])
	color := "green"
	switch code {
	case ExitFail:
		color = "red"
		msg = "fail " + msg
	case ExitWarn:
		color = "yellow"
		msg = "warn " + msg
	default:
		msg = "pass " + msg
	}
	return Badge{SchemaVersion: 1, Label: "demo eval gate", Message: msg, Color: color}
}

// WriteBadge writes shields JSON.
func WriteBadge(path string, badge Badge) error {
	b, err := json.MarshalIndent(badge, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// FlakyCase is a case whose pass bit was not stable across repeats.
type FlakyCase struct {
	ID     string `json:"id"`
	Passes int    `json:"passes"`
	Fails  int    `json:"fails"`
}

// DetectFlakes flags cases that both passed and failed across runs.
func DetectFlakes(runs []Run) []FlakyCase {
	type tally struct{ p, f int }
	m := map[string]*tally{}
	for _, run := range runs {
		for _, c := range run.Cases {
			t := m[c.ID]
			if t == nil {
				t = &tally{}
				m[c.ID] = t
			}
			if c.Pass {
				t.p++
			} else {
				t.f++
			}
		}
	}
	var out []FlakyCase
	for id, t := range m {
		if t.p > 0 && t.f > 0 {
			out = append(out, FlakyCase{ID: id, Passes: t.p, Fails: t.f})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// CompareReport describes paired flips between two runs.
func CompareReport(base, head Run) string {
	var b strings.Builder
	b.WriteString(Diff(base, head))
	flips := PairedFlips(base, head)
	fmt.Fprintf(&b, "\npaired flips: %d\n", len(flips))
	for _, f := range flips {
		fmt.Fprintf(&b, "- %s %v → %v\n", f.ID, f.FromPass, f.ToPass)
	}
	b.WriteString("significance caveat: flip counts are descriptive. A small golden set cannot support a strong claim that one run is better.\n")
	return b.String()
}
