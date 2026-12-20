package eval

import (
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

// GateConfig is cairn.eval.yaml.
type GateConfig struct {
	Gate Gate `yaml:"gate"`
}

// Gate holds metric thresholds and regression policy.
type Gate struct {
	Metrics    map[string]Threshold `yaml:"metrics"`
	Regression Regression           `yaml:"regression"`
	WarnExit   bool                 `yaml:"warn_nonzero"`
}

// Threshold is a pass/warn pair. Higher is better.
type Threshold struct {
	Pass float64 `yaml:"pass"`
	Warn float64 `yaml:"warn"`
}

// Regression compares against a baseline run.
type Regression struct {
	MaxDrop  float64 `yaml:"max_drop"`
	MinCases int     `yaml:"min_cases"`
}

// LoadGate reads gate config.
func LoadGate(path string) (GateConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return GateConfig{}, err
	}
	var cfg GateConfig
	if err := yaml.Load(b, &cfg, yaml.WithKnownFields()); err != nil {
		return GateConfig{}, err
	}
	if cfg.Gate.Regression.MinCases == 0 {
		cfg.Gate.Regression.MinCases = 30
	}
	if cfg.Gate.Regression.MaxDrop == 0 {
		cfg.Gate.Regression.MaxDrop = 0.03
	}
	return cfg, nil
}

const (
	// ExitPass means the gate passed.
	ExitPass = 0
	// ExitFail means the gate failed.
	ExitFail = 1
	// ExitWarn means the gate warned.
	ExitWarn = 2
)

// Evaluate applies the gate. Exit code 0 pass, 1 fail, 2 warn.
func Evaluate(run Run, cfg GateConfig, baseline *Run) (int, string) {
	var b strings.Builder
	code := ExitPass
	if cfg.Gate.Regression.MinCases > 0 && len(run.Cases) < cfg.Gate.Regression.MinCases {
		fmt.Fprintf(&b, "FAIL: dataset has %d cases; min_cases is %d\n", len(run.Cases), cfg.Gate.Regression.MinCases)
		return ExitFail, b.String()
	}
	for name, th := range cfg.Gate.Metrics {
		got := run.Metrics[name]
		switch {
		case got+1e-12 < th.Pass && (th.Warn == 0 || got+1e-12 < th.Warn):
			fmt.Fprintf(&b, "FAIL: %s=%.3f pass=%.3f\n", name, got, th.Pass)
			code = ExitFail
		case got+1e-12 < th.Pass:
			fmt.Fprintf(&b, "WARN: %s=%.3f pass=%.3f warn=%.3f\n", name, got, th.Pass, th.Warn)
			if code == ExitPass {
				code = ExitWarn
			}
		default:
			fmt.Fprintf(&b, "PASS: %s=%.3f\n", name, got)
		}
	}
	if baseline != nil {
		for name, th := range cfg.Gate.Metrics {
			_ = th
			drop := baseline.Metrics[name] - run.Metrics[name]
			if drop > cfg.Gate.Regression.MaxDrop {
				fmt.Fprintf(&b, "FAIL: %s dropped %.3f (max_drop %.3f)\n", name, drop, cfg.Gate.Regression.MaxDrop)
				code = ExitFail
			}
		}
	}
	return code, b.String()
}

// Diff describes metric deltas and flipped cases.
func Diff(base, head Run) string {
	var b strings.Builder
	b.WriteString("# Cairn eval diff\n\n")
	names := map[string]struct{}{}
	for k := range base.Metrics {
		names[k] = struct{}{}
	}
	for k := range head.Metrics {
		names[k] = struct{}{}
	}
	for name := range names {
		fmt.Fprintf(&b, "- %s: %.3f → %.3f (Δ %.3f)\n", name, base.Metrics[name], head.Metrics[name], head.Metrics[name]-base.Metrics[name])
	}
	basePass := map[string]bool{}
	for _, c := range base.Cases {
		basePass[c.ID] = c.Pass
	}
	b.WriteString("\n## Flipped cases\n")
	flips := 0
	for _, c := range head.Cases {
		if basePass[c.ID] && !c.Pass {
			flips++
			fmt.Fprintf(&b, "- %s pass→fail\n", c.ID)
			for _, h := range c.Hits {
				fmt.Fprintf(&b, "  - %s#%s score=%.4f\n", h.Path, h.Anchor, h.Score)
			}
		}
	}
	if flips == 0 {
		b.WriteString("- none\n")
	}
	return b.String()
}
