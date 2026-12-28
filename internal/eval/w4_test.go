package eval

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/provider"
)

func TestSynthesizeCandidatesAreUnreviewed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	body := "# Title\n\n## Failover\n\npromote the replica\n\n## Restore\n\nuse wal\n"
	if err := os.WriteFile(filepath.Join(dir, "db.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ds, err := SynthesizeCandidates(dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Cases) != 2 {
		t.Fatalf("cases %+v", ds.Cases)
	}
	for _, c := range ds.Cases {
		if c.IsReviewed() {
			t.Fatalf("synthesized case counted as reviewed: %+v", c)
		}
	}
	if ds.ReviewedOnly().Cases != nil && len(ds.ReviewedOnly().Cases) != 0 {
		t.Fatal("unreviewed leaked into reviewed set")
	}
}

func TestSynthesizeLLMFallsBackOnAbstain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "db.md"), []byte("## Failover\n\npromote\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ds, err := SynthesizeLLM(context.Background(), provider.FakeChat{}, dir, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Cases) != 1 {
		t.Fatalf("%+v", ds.Cases)
	}
	if !strings.Contains(ds.Cases[0].Question, "Failover") {
		t.Fatalf("expected heuristic fallback, got %q", ds.Cases[0].Question)
	}
}

func TestReviewGoldenFile(t *testing.T) {
	t.Parallel()
	in, err := LoadDataset(filepath.Join("testdata", "review-in.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := ApplyReviews(in, []ReviewDecision{
		{ID: "keep", Accept: true, Reviewer: "alex"},
		{ID: "drop", Accept: false, Reviewer: "alex"},
		{ID: "edit", Accept: true, Question: "How do I fail over?", Reviewer: "alex"},
	})
	want, err := LoadDataset(filepath.Join("testdata", "review-out.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cases) != len(want.Cases) {
		t.Fatalf("len %d vs %d", len(got.Cases), len(want.Cases))
	}
	for i := range want.Cases {
		g, w := got.Cases[i], want.Cases[i]
		if g.ID != w.ID || g.Question != w.Question || g.IsReviewed() != w.IsReviewed() || g.Reviewer != w.Reviewer {
			t.Fatalf("case %d got %+v want %+v", i, g, w)
		}
	}
	if n := len(got.ReviewedOnly().Cases); n != 2 {
		t.Fatalf("reviewed %d", n)
	}
}

func TestReviewInteractiveAccept(t *testing.T) {
	t.Parallel()
	f := false
	ds := Dataset{Corpus: t.TempDir(), Cases: []Case{{
		ID: "a", Question: "Q?", Reviewed: &f, Expect: Expect{Sources: []string{"missing.md#x"}},
	}}}
	got, err := ReviewInteractive(strings.NewReader("a\n"), ioDiscard{}, ds, ds.Corpus, "sam")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Cases[0].IsReviewed() || got.Cases[0].Reviewer != "sam" {
		t.Fatalf("%+v", got.Cases[0])
	}
}

func TestRagasRoundTrip(t *testing.T) {
	t.Parallel()
	ds := Dataset{Cases: []Case{{
		ID: "a", Question: "How do I fail over?", Answerable: true,
		Expect: Expect{Sources: []string{"db.md#failover"}, MustContain: []string{"promote the replica"}},
	}}}
	dir := t.TempDir()
	path := filepath.Join(dir, "ragas.jsonl")
	if err := WriteRagasJSONL(path, ExportRagas(ds)); err != nil {
		t.Fatal(err)
	}
	imported, err := ImportRagas(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported.Cases) != 1 || imported.Cases[0].Question != "How do I fail over?" {
		t.Fatalf("%+v", imported.Cases)
	}
	if imported.Cases[0].IsReviewed() {
		t.Fatal("imported cases must start unreviewed")
	}
	legacy := filepath.Join(dir, "legacy.jsonl")
	if err := os.WriteFile(legacy, []byte("{\"question\":\"Q?\",\"ground_truth\":\"fact\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := ImportRagas(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if old.Cases[0].Question != "Q?" || old.Cases[0].Expect.MustContain[0] != "fact" {
		t.Fatalf("%+v", old.Cases[0])
	}
}

func TestPromptfooRoundTrip(t *testing.T) {
	t.Parallel()
	ds := Dataset{Cases: []Case{{
		ID: "failover", Question: "How do I fail over?", Answerable: true,
		Expect: Expect{MustContain: []string{"promote the replica"}},
	}}}
	dir := t.TempDir()
	path := filepath.Join(dir, "promptfoo.yaml")
	if err := WritePromptfoo(path, ExportPromptfoo(ds)); err != nil {
		t.Fatal(err)
	}
	imported, err := ImportPromptfoo(path)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Cases[0].Question != "How do I fail over?" {
		t.Fatalf("%+v", imported.Cases[0])
	}
	if imported.Cases[0].Expect.MustContain[0] != "promote the replica" {
		t.Fatalf("%+v", imported.Cases[0].Expect)
	}
}

func TestCalibrateKnownKappa(t *testing.T) {
	t.Parallel()
	f := CalibrationFile{Version: 1, Threshold: 0.5, Examples: []CalibrationExample{
		{ID: "1", Human: true, Judge: 0.9},
		{ID: "2", Human: false, Judge: 0.1},
		{ID: "3", Human: true, Judge: 0.8},
		{ID: "4", Human: false, Judge: 0.2},
	}}
	res, err := Calibrate(f)
	if err != nil {
		t.Fatal(err)
	}
	if res.Kappa < 0.99 {
		t.Fatalf("%+v", res)
	}
}

func TestDetectFlakesAndBadge(t *testing.T) {
	t.Parallel()
	runs := []Run{
		{Cases: []CaseResult{{ID: "a", Pass: true}, {ID: "b", Pass: true}}},
		{Cases: []CaseResult{{ID: "a", Pass: false}, {ID: "b", Pass: true}}},
	}
	flakes := DetectFlakes(runs)
	if len(flakes) != 1 || flakes[0].ID != "a" {
		t.Fatalf("%+v", flakes)
	}
	badge := BadgeFromRun(Run{Metrics: map[string]float64{"hit_at_5": 1}}, ExitPass)
	if badge.SchemaVersion != 1 || badge.Color != "green" || badge.Label != "demo eval gate" {
		t.Fatalf("%+v", badge)
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }

var _ io.Writer = ioDiscard{}

func TestLoadLegacyGoldenSetStillWorks(t *testing.T) {
	ds, err := LoadDataset(filepath.Join("..", "..", "eval", "set.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.ReviewedOnly().Cases) != len(ds.Cases) {
		t.Fatal("legacy cases without reviewed must count")
	}
}
