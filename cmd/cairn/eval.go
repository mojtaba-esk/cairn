package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mojtaba-esk/cairn/internal/eval"
	"github.com/mojtaba-esk/cairn/internal/provider"
)

func evalCmd(cfgPath *string) *cobra.Command {
	cmd := &cobra.Command{Use: "eval", Short: "Run and gate retrieval evals"}
	cmd.AddCommand(
		evalRunCmd(cfgPath),
		evalDiffCmd(),
		evalGateCmd(),
		evalExportCmd(),
		evalImportCmd(),
		evalSynthCmd(cfgPath),
		evalReviewCmd(),
		evalReportCmd(),
		evalHistoryCmd(),
		evalBadgeCmd(),
		evalFlakeCmd(cfgPath),
		evalCalibrateCmd(),
		evalExplainCmd(),
	)
	return cmd
}

func evalRunCmd(cfgPath *string) *cobra.Command {
	var setFile, out, mode string
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run a golden set",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, cfg, err := loadApp(ctx, *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			ds, err := eval.LoadDataset(setFile)
			if err != nil {
				return err
			}
			if n := ds.UnreviewedCount(); n > 0 {
				fmt.Fprintf(os.Stderr, "skipping %d unreviewed cases; they do not count in gates\n", n)
			}
			if mode == "replay" || mode == "live" {
				rec := provider.Recorder{
					Dir:      cfg.Eval.CassetteDir,
					Embedder: a.Embed,
					Chatter:  a.Chat,
					Live:     mode == "live",
					Replay:   mode == "replay",
				}
				a.Embed = rec
				a.Chat = rec
				a.Ingest.Embed = rec
			}
			if ds.Corpus != "" {
				if _, err := a.IngestPath(ctx, ds.Corpus); err != nil {
					return err
				}
			}
			result, err := eval.Runner{App: a}.Execute(ctx, ds)
			if err != nil {
				return err
			}
			if out == "" {
				out = "run.json"
			}
			if err := eval.WriteRun(out, result); err != nil {
				return err
			}
			fmt.Printf("wrote %s metrics=%v\n", out, result.Metrics)
			fmt.Print(eval.Report(ds, result, 400, 1))
			return nil
		},
	}
	cmd.Flags().StringVarP(&setFile, "file", "f", "eval/set.yaml", "golden set")
	cmd.Flags().StringVarP(&out, "out", "o", "run.json", "output artifact")
	cmd.Flags().StringVar(&mode, "mode", "live", "live or replay")
	return cmd
}

func evalDiffCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "diff [base] [head]",
		Args:  cobra.ExactArgs(2),
		Short: "Diff two run artifacts",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := eval.ReadRun(args[0])
			if err != nil {
				return err
			}
			head, err := eval.ReadRun(args[1])
			if err != nil {
				return err
			}
			fmt.Print(eval.CompareReport(base, head))
			return nil
		},
	}
}

func evalGateCmd() *cobra.Command {
	var gateCfg string
	cmd := &cobra.Command{
		Use:   "gate [run.json]",
		Args:  cobra.ExactArgs(1),
		Short: "Apply the eval gate",
		RunE: func(cmd *cobra.Command, args []string) error {
			run, err := eval.ReadRun(args[0])
			if err != nil {
				return err
			}
			cfg, err := eval.LoadGate(gateCfg)
			if err != nil {
				return err
			}
			code, report := eval.Evaluate(run, cfg, nil)
			fmt.Print(report)
			if code != eval.ExitPass {
				os.Exit(code)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&gateCfg, "config", "eval/cairn.eval.yaml", "gate config")
	return cmd
}

func evalExportCmd() *cobra.Command {
	var setFile, format, out, runPath string
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export Ragas JSONL or promptfoo YAML from reviewed cases",
		RunE: func(cmd *cobra.Command, args []string) error {
			ds, err := eval.LoadDataset(setFile)
			if err != nil {
				return err
			}
			switch format {
			case "ragas-jsonl", "ragas":
				rows := eval.ExportRagas(ds)
				if runPath != "" {
					run, err := eval.ReadRun(runPath)
					if err != nil {
						return err
					}
					rows = eval.ExportRagasFromRun(ds, run)
				}
				if out == "" || out == "-" {
					enc := json.NewEncoder(os.Stdout)
					for _, row := range rows {
						if err := enc.Encode(row); err != nil {
							return err
						}
					}
					return nil
				}
				return eval.WriteRagasJSONL(out, rows)
			case "ragas-legacy-jsonl":
				for _, c := range ds.ReviewedOnly().Cases {
					row := map[string]any{"question": c.Question, "ground_truth": strings.Join(c.Expect.MustContain, " ")}
					b, err := json.Marshal(row)
					if err != nil {
						return err
					}
					fmt.Println(string(b))
				}
				return nil
			case "promptfoo", "promptfoo-yaml":
				pf := eval.ExportPromptfoo(ds)
				if out == "" || out == "-" {
					return fmt.Errorf("promptfoo export requires --out")
				}
				return eval.WritePromptfoo(out, pf)
			default:
				return fmt.Errorf("unknown export format %q", format)
			}
		},
	}
	cmd.Flags().StringVarP(&setFile, "file", "f", "eval/set.yaml", "golden set")
	cmd.Flags().StringVar(&format, "format", "ragas-jsonl", "ragas-jsonl, ragas-legacy-jsonl, or promptfoo")
	cmd.Flags().StringVarP(&out, "out", "o", "-", "output path, or - for stdout")
	cmd.Flags().StringVar(&runPath, "from-run", "", "optional run.json to fill retrieved_contexts and response")
	return cmd
}

func evalImportCmd() *cobra.Command {
	var format, in, out string
	cmd := &cobra.Command{
		Use:   "import",
		Short: "Import Ragas JSONL or promptfoo YAML as unreviewed candidates",
		RunE: func(cmd *cobra.Command, args []string) error {
			var ds eval.Dataset
			var err error
			switch format {
			case "ragas-jsonl", "ragas":
				ds, err = eval.ImportRagas(in)
			case "promptfoo", "promptfoo-yaml":
				ds, err = eval.ImportPromptfoo(in)
			default:
				return fmt.Errorf("unknown import format %q", format)
			}
			if err != nil {
				return err
			}
			if out == "" {
				out = "eval/imported.yaml"
			}
			if err := eval.WriteDataset(out, ds); err != nil {
				return err
			}
			fmt.Printf("wrote %s cases=%d (reviewed: false)\n", out, len(ds.Cases))
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "ragas-jsonl", "ragas-jsonl or promptfoo")
	cmd.Flags().StringVarP(&in, "in", "i", "", "input file")
	cmd.Flags().StringVarP(&out, "out", "o", "eval/imported.yaml", "output golden set")
	_ = cmd.MarkFlagRequired("in")
	return cmd
}

func evalSynthCmd(cfgPath *string) *cobra.Command {
	var corpus, out string
	var limit int
	var llm bool
	cmd := &cobra.Command{
		Use:   "synthesize",
		Short: "Generate unreviewed candidate cases from a corpus",
		RunE: func(cmd *cobra.Command, args []string) error {
			var ds eval.Dataset
			var err error
			if llm {
				ctx := cmd.Context()
				a, _, err := loadApp(ctx, *cfgPath, false)
				if err != nil {
					return err
				}
				defer a.Close()
				ds, err = eval.SynthesizeLLM(ctx, a.Chat, corpus, limit)
				if err != nil {
					return err
				}
			} else {
				ds, err = eval.SynthesizeCandidates(corpus, limit)
				if err != nil {
					return err
				}
			}
			if out == "" {
				out = "eval/candidates.yaml"
			}
			if err := eval.WriteDataset(out, ds); err != nil {
				return err
			}
			fmt.Printf("wrote %s cases=%d reviewed=false\n", out, len(ds.Cases))
			return nil
		},
	}
	cmd.Flags().StringVar(&corpus, "corpus", "examples/runbooks", "corpus directory")
	cmd.Flags().StringVarP(&out, "out", "o", "eval/candidates.yaml", "output golden set")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum candidates")
	cmd.Flags().BoolVar(&llm, "llm", false, "ask the configured chat model for questions")
	return cmd
}

func evalReviewCmd() *cobra.Command {
	var setFile, out, reviewer, accept, reject, editID, editQ string
	cmd := &cobra.Command{
		Use:   "review",
		Short: "Accept, edit, or reject candidate cases",
		RunE: func(cmd *cobra.Command, args []string) error {
			ds, err := eval.LoadDataset(setFile)
			if err != nil {
				return err
			}
			if reviewer == "" {
				reviewer = os.Getenv("CAIRN_REVIEWER")
			}
			if reviewer == "" {
				reviewer = os.Getenv("USER")
			}
			if accept != "" || reject != "" || editID != "" {
				var decisions []eval.ReviewDecision
				for _, id := range splitCSV(accept) {
					decisions = append(decisions, eval.ReviewDecision{ID: id, Accept: true, Reviewer: reviewer})
				}
				for _, id := range splitCSV(reject) {
					decisions = append(decisions, eval.ReviewDecision{ID: id, Accept: false, Reviewer: reviewer})
				}
				if editID != "" {
					decisions = append(decisions, eval.ReviewDecision{ID: editID, Accept: true, Question: editQ, Reviewer: reviewer})
				}
				ds = eval.ApplyReviews(ds, decisions)
			} else {
				ds, err = eval.ReviewInteractive(os.Stdin, os.Stdout, ds, ds.Corpus, reviewer)
				if err != nil {
					return err
				}
			}
			if out == "" {
				out = setFile
			}
			if err := eval.WriteDataset(out, ds); err != nil {
				return err
			}
			fmt.Printf("wrote %s reviewed=%d unreviewed=%d\n", out, len(ds.ReviewedOnly().Cases), ds.UnreviewedCount())
			return nil
		},
	}
	cmd.Flags().StringVarP(&setFile, "file", "f", "eval/candidates.yaml", "candidate golden set")
	cmd.Flags().StringVarP(&out, "out", "o", "", "output path; default is --file")
	cmd.Flags().StringVar(&reviewer, "reviewer", "", "reviewer identity stored in the golden set")
	cmd.Flags().StringVar(&accept, "accept", "", "comma-separated case ids to accept")
	cmd.Flags().StringVar(&reject, "reject", "", "comma-separated case ids to reject")
	cmd.Flags().StringVar(&editID, "edit", "", "case id to edit and accept")
	cmd.Flags().StringVar(&editQ, "question", "", "replacement question for --edit")
	return cmd
}

func evalReportCmd() *cobra.Command {
	var setFile string
	cmd := &cobra.Command{
		Use:   "report [run.json]",
		Short: "Print metrics, bootstrap intervals, tags, and failure explanations",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			run, err := eval.ReadRun(args[0])
			if err != nil {
				return err
			}
			ds := eval.Dataset{}
			if setFile != "" {
				ds, err = eval.LoadDataset(setFile)
				if err != nil {
					return err
				}
			}
			fmt.Print(eval.Report(ds, run, 400, 1))
			return nil
		},
	}
	cmd.Flags().StringVarP(&setFile, "file", "f", "eval/set.yaml", "golden set for tag breakdown")
	return cmd
}

func evalHistoryCmd() *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "history",
		Short: "List stored eval run artifacts",
		RunE: func(cmd *cobra.Command, args []string) error {
			entries, err := eval.History(dir)
			if err != nil {
				return err
			}
			for _, e := range entries {
				fmt.Printf("%s dataset=%s cases=%d hit_at_5=%.3f mrr=%.3f\n", e.CreatedAt.Format("2006-01-02T15:04:05Z"), e.Dataset, e.Cases, e.Metrics["hit_at_5"], e.Metrics["mrr"])
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "eval/runs", "directory of run artifacts")
	return cmd
}

func evalBadgeCmd() *cobra.Command {
	var gateCfg, out string
	cmd := &cobra.Command{
		Use:   "badge [run.json]",
		Args:  cobra.ExactArgs(1),
		Short: "Write a shields-compatible eval badge",
		RunE: func(cmd *cobra.Command, args []string) error {
			run, err := eval.ReadRun(args[0])
			if err != nil {
				return err
			}
			cfg, err := eval.LoadGate(gateCfg)
			if err != nil {
				return err
			}
			code, _ := eval.Evaluate(run, cfg, nil)
			badge := eval.BadgeFromRun(run, code)
			if out == "" || out == "-" {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(badge)
			}
			return eval.WriteBadge(out, badge)
		},
	}
	cmd.Flags().StringVar(&gateCfg, "config", "eval/cairn.eval.yaml", "gate config")
	cmd.Flags().StringVarP(&out, "out", "o", "-", "output path")
	return cmd
}

func evalFlakeCmd(cfgPath *string) *cobra.Command {
	var setFile, mode string
	var n int
	cmd := &cobra.Command{
		Use:   "flake",
		Short: "Repeat an eval and flag cases whose pass bit is unstable",
		RunE: func(cmd *cobra.Command, args []string) error {
			if n < 2 {
				return fmt.Errorf("--repeat must be at least 2")
			}
			ctx := cmd.Context()
			a, cfg, err := loadApp(ctx, *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			ds, err := eval.LoadDataset(setFile)
			if err != nil {
				return err
			}
			if mode == "replay" || mode == "live" {
				rec := provider.Recorder{
					Dir:      cfg.Eval.CassetteDir,
					Embedder: a.Embed,
					Chatter:  a.Chat,
					Live:     mode == "live",
					Replay:   mode == "replay",
				}
				a.Embed = rec
				a.Chat = rec
				a.Ingest.Embed = rec
			}
			if ds.Corpus != "" {
				if _, err := a.IngestPath(ctx, ds.Corpus); err != nil {
					return err
				}
			}
			var runs []eval.Run
			for i := 0; i < n; i++ {
				run, err := eval.Runner{App: a}.Execute(ctx, ds)
				if err != nil {
					return err
				}
				runs = append(runs, run)
			}
			flakes := eval.DetectFlakes(runs)
			if len(flakes) == 0 {
				fmt.Printf("no flaky cases across %d runs\n", n)
				return nil
			}
			for _, f := range flakes {
				fmt.Printf("flaky %s passes=%d fails=%d\n", f.ID, f.Passes, f.Fails)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&setFile, "file", "f", "eval/set.yaml", "golden set")
	cmd.Flags().StringVar(&mode, "mode", "replay", "live or replay")
	cmd.Flags().IntVarP(&n, "repeat", "n", 3, "repeat count")
	return cmd
}

func evalCalibrateCmd() *cobra.Command {
	var path string
	cmd := &cobra.Command{
		Use:   "calibrate",
		Short: "Compare LLM-judge labels with human labels using Cohen's kappa",
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := eval.LoadCalibration(path)
			if err != nil {
				return err
			}
			res, err := eval.Calibrate(f)
			if err != nil {
				return err
			}
			fmt.Print(eval.FormatCalibration(res))
			return nil
		},
	}
	cmd.Flags().StringVarP(&path, "file", "f", "eval/calibration.yaml", "human-labeled judge sample")
	return cmd
}

func evalExplainCmd() *cobra.Command {
	var caseID string
	cmd := &cobra.Command{
		Use:   "explain [run.json]",
		Args:  cobra.ExactArgs(1),
		Short: "Explain failed cases",
		RunE: func(cmd *cobra.Command, args []string) error {
			run, err := eval.ReadRun(args[0])
			if err != nil {
				return err
			}
			found := false
			for _, c := range run.Cases {
				if caseID != "" && c.ID != caseID {
					continue
				}
				if caseID == "" && c.Pass {
					continue
				}
				fmt.Print(eval.ExplainFailure(c))
				found = true
			}
			if !found {
				return fmt.Errorf("no matching case")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&caseID, "case", "", "optional case id")
	return cmd
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
