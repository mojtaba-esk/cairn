package eval

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/store"
)

func TestLoadDatasetAndRunRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "set.yaml")
	if err := os.WriteFile(path, []byte("version: 1\nname: t\ncases:\n  - id: a\n    question: q\n    answerable: true\n    expect:\n      sources: [a.md#h]\n      supporting_sources: [b.md]\n      answer_facts: [\"42\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ds, err := LoadDataset(path)
	if err != nil {
		t.Fatal(err)
	}
	if ds.Name != "t" || len(ds.Cases) != 1 {
		t.Fatalf("%+v", ds)
	}
	if got := ds.Cases[0].Expect.SupportingSources; len(got) != 1 || got[0] != "b.md" {
		t.Fatalf("supporting sources: %+v", ds.Cases[0].Expect)
	}
	if got := ds.Cases[0].Expect.AnswerFacts; len(got) != 1 || got[0] != "42" {
		t.Fatalf("answer facts: %+v", ds.Cases[0].Expect)
	}
	run := Run{Version: 1, Dataset: "t", Metrics: map[string]float64{"mrr": 1}, Cases: []CaseResult{{ID: "a", Pass: true}}}
	out := filepath.Join(dir, "runs", "run.json")
	if err := WriteRun(out, run); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRun(out)
	if err != nil {
		t.Fatal(err)
	}
	if got.Dataset != "t" {
		t.Fatalf("%+v", got)
	}
}

func TestDiffAndHelpers(t *testing.T) {
	t.Parallel()
	base := Run{Metrics: map[string]float64{"mrr": 0.9}, Cases: []CaseResult{{ID: "a", Pass: true}}}
	head := Run{Metrics: map[string]float64{"mrr": 0.5}, Cases: []CaseResult{{ID: "a", Pass: false, Hits: []HitSnap{{Path: "a.md"}}}}}
	d := Diff(base, head)
	if d == "" {
		t.Fatal("empty diff")
	}
	if recallAtK([]int{1, 2, 3}, 2, 5) != 1 {
		t.Fatal("recall cap")
	}
	if percentile([]float64{1, 2, 3, 4}, 50) == 0 {
		t.Fatal("percentile")
	}
	if percentile(nil, 50) != 0 {
		t.Fatal("empty percentile")
	}
	if citationCorrect(nil, []string{"a"}) != 0 {
		t.Fatal("empty cites")
	}
	if hitAtK(nil, 5) != 0 {
		t.Fatal("miss")
	}
	if extractJSON("xx {\"a\":1} yy") != "{\"a\":1}" {
		t.Fatal("json extract")
	}
	if heuristicScore("", "x") != 0 {
		t.Fatal("heuristic")
	}
	if stringChecks("hello", []string{"hello"}, true) != 1 {
		t.Fatal("must contain")
	}
	if stringChecks("hello", []string{"nope"}, false) != 1 {
		t.Fatal("must not contain")
	}
	cites := []generate.Citation{{Path: "payments-db.md", Heading: []string{"Failover"}}}
	if citationCorrect(cites, []string{"payments-db.md#failover"}) != 1 {
		t.Fatal("citation")
	}
	h := store.Chunk{ID: uuid.New(), Path: "payments-db.md", HeadingAnchor: "failover"}
	if !matchSource([]string{"runbooks/payments-db.md#failover"}, h) {
		t.Fatal("match")
	}
	if matchSource([]string{"README.md#prerequisites"}, store.Chunk{Path: "fibre/cmd/README.md", HeadingAnchor: "prerequisites"}) {
		t.Fatal("basename collision")
	}
	if !matchSource([]string{"README.md#prerequisites"}, store.Chunk{Path: "README.md", HeadingAnchor: "prerequisites"}) {
		t.Fatal("exact readme")
	}
	if !matchSource([]string{"specs/src/namespace.md#id"}, store.Chunk{Path: "celestia-app/specs/src/namespace.md", HeadingAnchor: "id"}) {
		t.Fatal("directory suffix")
	}
	if matchSource([]string{"namespace.md#id"}, store.Chunk{Path: "specs/src/namespace.md", HeadingAnchor: "id"}) {
		t.Fatal("bare filename must not match a nested path")
	}
	if fileHitAtK([]string{"README.md#prerequisites"}, []store.Chunk{{Path: "README.md", HeadingAnchor: "usage"}}, 5) != 1 {
		t.Fatal("file hit")
	}
	if fileHitAtK([]string{"README.md#prerequisites"}, []store.Chunk{{Path: "fibre/cmd/README.md", HeadingAnchor: "prerequisites"}}, 5) != 0 {
		t.Fatal("file collision")
	}
	if citationSupport([]generate.Citation{{Path: "docs/maintainers/app-hash-mismatch.md", Heading: []string{"Package The Evidence"}}}, []string{"docs/maintainers/app-hash-mismatch.md"}) != 1 {
		t.Fatal("file-level supporting citation")
	}
	if citationSupport([]generate.Citation{{Path: "docs/release-notes/release-notes.md", Heading: []string{"Supported operating systems"}}}, []string{"README.md#prerequisites"}) != 0 {
		t.Fatal("unsupported citation")
	}
	if recallAtK(nil, 0, 5) != 1 {
		t.Fatal("empty expected")
	}
	if mrr(nil) != 0 {
		t.Fatal("empty mrr")
	}
	if ndcg(nil, 5) != 0 {
		t.Fatal("empty ndcg")
	}
	if percentile([]float64{1, 9}, 100) != 9 {
		t.Fatal("p100")
	}
	if filepathDir("run.json") != "" {
		t.Fatal("no dir")
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := LoadDataset("missing-set.yaml"); err == nil {
		t.Fatal("dataset")
	}
	if _, err := ReadRun("missing-run.json"); err == nil {
		t.Fatal("run")
	}
	if _, err := LoadGate("missing-gate.yaml"); err == nil {
		t.Fatal("gate")
	}
	if err := WriteRun(filepath.Join(t.TempDir(), "plain.json"), Run{Dataset: "x"}); err != nil {
		t.Fatal(err)
	}
}

func TestGateWarnAndRegression(t *testing.T) {
	t.Parallel()
	cfg := GateConfig{Gate: Gate{
		Metrics:    map[string]Threshold{"mrr": {Pass: 0.9, Warn: 0.7}},
		Regression: Regression{MinCases: 1, MaxDrop: 0.03},
	}}
	run := Run{Cases: []CaseResult{{ID: "a"}}, Metrics: map[string]float64{"mrr": 0.8}}
	code, _ := Evaluate(run, cfg, nil)
	if code != ExitWarn {
		t.Fatalf("warn %d", code)
	}
	base := Run{Metrics: map[string]float64{"mrr": 0.95}}
	run.Metrics["mrr"] = 0.9
	code, _ = Evaluate(run, cfg, &base)
	if code != ExitFail {
		t.Fatalf("drop %d", code)
	}
}

func TestLoadGateDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gate.yaml")
	if err := os.WriteFile(path, []byte("gate:\n  metrics:\n    mrr: {pass: 0.5}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadGate(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Gate.Regression.MinCases != 30 || cfg.Gate.Regression.MaxDrop != 0.03 {
		t.Fatalf("%+v", cfg.Gate.Regression)
	}
	code, _ := Evaluate(Run{Cases: make([]CaseResult, 2), Metrics: map[string]float64{"mrr": 0.9}}, cfg, nil)
	if code != ExitFail {
		t.Fatal("min cases")
	}
}

func TestUnsupportedDatasetVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "set.yaml")
	if err := os.WriteFile(path, []byte("version: 2\nname: t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDataset(path); err == nil {
		t.Fatal("expected version error")
	}
}
