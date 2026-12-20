package eval

import (
	"math"
	"strings"
	"testing"
)

func TestBootstrapKnownMean(t *testing.T) {
	t.Parallel()
	iv := BootstrapMean("x", []float64{1, 1, 1, 1}, 200, 1)
	if iv.Mean != 1 || iv.Low != 1 || iv.High != 1 {
		t.Fatalf("%+v", iv)
	}
	iv = BootstrapMean("x", []float64{0, 1}, 400, 7)
	if iv.Mean != 0.5 {
		t.Fatalf("mean %v", iv.Mean)
	}
	if iv.Low > iv.Mean || iv.High < iv.Mean {
		t.Fatalf("interval %+v", iv)
	}
}

func TestCohenKappaPerfectAndChance(t *testing.T) {
	t.Parallel()
	k, err := CohenKappa([]bool{true, false, true, false}, []bool{true, false, true, false})
	if err != nil || math.Abs(k-1) > 1e-9 {
		t.Fatalf("perfect kappa %v %v", k, err)
	}
	k, err = CohenKappa([]bool{true, true, false, false}, []bool{true, false, true, false})
	if err != nil {
		t.Fatal(err)
	}
	if k >= 0.5 {
		t.Fatalf("expected weak kappa, got %v", k)
	}
}

func TestReviewedDefaultAndFilter(t *testing.T) {
	t.Parallel()
	f := false
	ds := Dataset{Cases: []Case{
		{ID: "legacy"},
		{ID: "synth", Reviewed: &f},
	}}
	got := ds.ReviewedOnly()
	if len(got.Cases) != 1 || got.Cases[0].ID != "legacy" {
		t.Fatalf("%+v", got.Cases)
	}
	if ds.UnreviewedCount() != 1 {
		t.Fatal("unreviewed count")
	}
}

func TestExplainGenerationMiss(t *testing.T) {
	t.Parallel()
	txt := ExplainFailure(CaseResult{
		ID: "x", Answerable: true, Metrics: map[string]float64{"hit_at_k": 1, "mrr": 1, "must_contain": 0},
	})
	if !strings.Contains(txt, "generation") {
		t.Fatalf("%s", txt)
	}
}

func TestWarnSmallSample(t *testing.T) {
	t.Parallel()
	if WarnSmallSample(10, 30) == "" {
		t.Fatal("expected warning")
	}
	if WarnSmallSample(42, 30) != "" {
		t.Fatal("no warning")
	}
}

func TestPairedFlips(t *testing.T) {
	t.Parallel()
	base := Run{Cases: []CaseResult{{ID: "a", Pass: true}, {ID: "b", Pass: false}}}
	head := Run{Cases: []CaseResult{{ID: "a", Pass: false}, {ID: "b", Pass: false}}}
	flips := PairedFlips(base, head)
	if len(flips) != 1 || flips[0].ID != "a" {
		t.Fatalf("%+v", flips)
	}
}
