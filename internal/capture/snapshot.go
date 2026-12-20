package capture

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Meta is snapshot front matter.
type Meta struct {
	System     string    `json:"system"`
	Version    string    `json:"version"`
	WindowFrom time.Time `json:"window_from"`
	WindowTo   time.Time `json:"window_to"`
	Symptom    string    `json:"symptom"`
	Resolution string    `json:"resolution,omitempty"`
	Severity   string    `json:"severity,omitempty"`
	Tool       string    `json:"tool"`
	CapturedAt time.Time `json:"captured_at"`
}

// MetricSummary is a bounded Prometheus query result.
type MetricSummary struct {
	Query  string `json:"query"`
	Series int    `json:"series"`
	Points int    `json:"points"`
	Note   string `json:"note"`
}

// Snapshot is a rendered incident document.
type Snapshot struct {
	Meta        Meta            `json:"meta"`
	Redactions  RedactCounts    `json:"redactions"`
	Signatures  []Signature     `json:"signatures"`
	Excerpts    []string        `json:"excerpts"`
	Metrics     []MetricSummary `json:"metrics,omitempty"`
	ConfigDiffs []string        `json:"config_diffs,omitempty"`
	Markdown    string          `json:"-"`
	Bytes       int             `json:"bytes"`
}

// BuildOptions controls snapshot construction.
type BuildOptions struct {
	Meta          Meta
	Lines         []Line
	Metrics       []MetricSummary
	ConfigDiffs   []string
	MaxBytes      int
	MaxSignatures int
	ExampleCap    int
}

// Build redacts, groups, and renders a snapshot under MaxBytes.
func Build(opt BuildOptions) (Snapshot, error) {
	if opt.MaxBytes <= 0 {
		opt.MaxBytes = 256 << 10
	}
	if opt.MaxSignatures <= 0 {
		opt.MaxSignatures = 50
	}
	if opt.ExampleCap <= 0 {
		opt.ExampleCap = 3
	}
	var counts RedactCounts
	clean := make([]Line, 0, len(opt.Lines))
	for _, ln := range opt.Lines {
		raw, n := Redact(ln.Raw)
		msg, n2 := Redact(ln.Message)
		counts.add(n)
		counts.add(n2)
		ln.Raw = raw
		ln.Message = msg
		clean = append(clean, ln)
	}
	sigs := GroupSignatures(clean, opt.ExampleCap)
	if len(sigs) > opt.MaxSignatures {
		sigs = sigs[:opt.MaxSignatures]
	}
	var excerpts []string
	for _, sig := range sigs {
		for _, ex := range sig.Examples {
			excerpts = append(excerpts, ex)
			if len(excerpts) >= 40 {
				break
			}
		}
		if len(excerpts) >= 40 {
			break
		}
	}
	if len(excerpts) == 0 {
		for _, ln := range CollapseRepeats(clean) {
			excerpts = append(excerpts, ln.Raw)
			if len(excerpts) >= 40 {
				break
			}
		}
	}
	snap := Snapshot{
		Meta:        opt.Meta,
		Redactions:  counts,
		Signatures:  sigs,
		Excerpts:    excerpts,
		Metrics:     opt.Metrics,
		ConfigDiffs: opt.ConfigDiffs,
	}
	md := render(snap)
	for utf8.ValidString(md) && len(md) > opt.MaxBytes && len(snap.Excerpts) > 0 {
		snap.Excerpts = snap.Excerpts[:len(snap.Excerpts)-1]
		md = render(snap)
	}
	for len(md) > opt.MaxBytes && len(snap.Signatures) > 1 {
		snap.Signatures = snap.Signatures[:len(snap.Signatures)-1]
		md = render(snap)
	}
	if len(md) > opt.MaxBytes {
		return Snapshot{}, fmt.Errorf("snapshot is %d bytes after truncation; raise --max-bytes or narrow the window (limit %d)", len(md), opt.MaxBytes)
	}
	snap.Markdown = md
	snap.Bytes = len(md)
	return snap, nil
}

func render(s Snapshot) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "system: %q\n", s.Meta.System)
	fmt.Fprintf(&b, "version: %q\n", s.Meta.Version)
	fmt.Fprintf(&b, "severity: %q\n", s.Meta.Severity)
	fmt.Fprintf(&b, "window_from: %q\n", s.Meta.WindowFrom.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "window_to: %q\n", s.Meta.WindowTo.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "captured_at: %q\n", s.Meta.CapturedAt.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "tool: %q\n", s.Meta.Tool)
	b.WriteString("---\n\n")
	b.WriteString("# Incident snapshot\n\n")
	if s.Meta.Symptom != "" {
		fmt.Fprintf(&b, "## Symptom\n\n%s\n\n", s.Meta.Symptom)
	}
	if s.Meta.Resolution != "" {
		fmt.Fprintf(&b, "## Resolution notes\n\n%s\n\n", s.Meta.Resolution)
	}
	fmt.Fprintf(&b, "## Redaction\n\nMasked %d secrets or PII values. Secret text is not stored.\n\n", s.Redactions.Total())
	b.WriteString("## Error signatures\n\n")
	b.WriteString("| Count | First | Last | Signature |\n|---|---|---|---|\n")
	for _, sig := range s.Signatures {
		fmt.Fprintf(&b, "| %d | %s | %s | `%s` |\n", sig.Count, fmtTime(sig.First), fmtTime(sig.Last), escapePipe(sig.Key))
	}
	b.WriteString("\n## Representative excerpts\n\n")
	for _, ex := range s.Excerpts {
		fmt.Fprintf(&b, "- `%s`\n", strings.ReplaceAll(ex, "`", "'"))
	}
	if len(s.Metrics) > 0 {
		b.WriteString("\n## Metric summaries\n\n")
		for _, m := range s.Metrics {
			fmt.Fprintf(&b, "- `%s`: series=%d points=%d %s\n", m.Query, m.Series, m.Points, m.Note)
		}
	}
	if len(s.ConfigDiffs) > 0 {
		b.WriteString("\n## Config diffs\n\n")
		for _, d := range s.ConfigDiffs {
			fmt.Fprintf(&b, "```\n%s\n```\n", d)
		}
	}
	b.WriteString("\n")
	return b.String()
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.UTC().Format(time.RFC3339)
}

func escapePipe(s string) string {
	return strings.ReplaceAll(s, "|", "/")
}

// SidecarJSON returns the JSON sidecar without markdown.
func SidecarJSON(s Snapshot) ([]byte, error) {
	s.Markdown = ""
	return json.MarshalIndent(s, "", "  ")
}
