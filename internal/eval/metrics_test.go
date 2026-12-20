package eval

import "testing"

func TestHitMRRNDCG(t *testing.T) {
	t.Parallel()
	ranks := []int{2}
	if hitAtK(ranks, 5) != 1 {
		t.Fatal("hit")
	}
	if mrr(ranks) != 0.5 {
		t.Fatalf("mrr %f", mrr(ranks))
	}
	if ndcg([]int{1}, 5) != 1 {
		t.Fatalf("ndcg %f", ndcg([]int{1}, 5))
	}
}

func TestGateFailAndPass(t *testing.T) {
	t.Parallel()
	cfg := GateConfig{Gate: Gate{
		Metrics: map[string]Threshold{
			"hit_at_k": {Pass: 0.9, Warn: 0.8},
		},
		Regression: Regression{MinCases: 1, MaxDrop: 0.03},
	}}
	run := Run{Cases: []CaseResult{{ID: "a"}}, Metrics: map[string]float64{"hit_at_k": 0.5}}
	code, _ := Evaluate(run, cfg, nil)
	if code != ExitFail {
		t.Fatalf("code %d", code)
	}
	run.Metrics["hit_at_k"] = 0.95
	code, _ = Evaluate(run, cfg, nil)
	if code != ExitPass {
		t.Fatalf("code %d", code)
	}
}
