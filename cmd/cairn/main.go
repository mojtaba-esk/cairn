// Command cairn is the Cairn CLI and server entrypoint.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mojtaba-esk/cairn/internal/api"
	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/eval"
	"github.com/mojtaba-esk/cairn/internal/obs"
	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/retrieve"
	"github.com/mojtaba-esk/cairn/internal/version"
)

func main() {
	if err := root().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func root() *cobra.Command {
	var cfgPath string
	cmd := &cobra.Command{
		Use:           "cairn",
		Short:         "Self-hosted RAG server with a built-in eval gate",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.PersistentFlags().StringVarP(&cfgPath, "config", "c", "cairn.yaml", "config file")

	cmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println(version.Version)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "init",
		Short: "Write a starter cairn.yaml",
		RunE: func(cmd *cobra.Command, args []string) error {
			return config.WriteStarter(cfgPath)
		},
	})
	cmd.AddCommand(migrateCmd(&cfgPath))
	cmd.AddCommand(serveCmd(&cfgPath))
	cmd.AddCommand(ingestCmd(&cfgPath))
	cmd.AddCommand(askCmd(&cfgPath))
	cmd.AddCommand(reindexCmd(&cfgPath))
	cmd.AddCommand(evalCmd(&cfgPath))
	cmd.AddCommand(demoCmd(&cfgPath))
	return cmd
}

func loadApp(ctx context.Context, cfgPath string, serverLog bool) (*app.App, config.Config, error) {
	return loadAppDim(ctx, cfgPath, serverLog, true)
}

func loadAppDim(ctx context.Context, cfgPath string, serverLog, ensureDim bool) (*app.App, config.Config, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, cfg, err
	}
	a, err := app.Open(ctx, cfg)
	if err != nil {
		return nil, cfg, err
	}
	if err := a.Store.Migrate(ctx); err != nil {
		a.Close()
		return nil, cfg, err
	}
	if ensureDim {
		if err := a.Store.EnsureDim(ctx, cfg.Embed.Dim); err != nil {
			a.Close()
			return nil, cfg, err
		}
	}
	_ = serverLog
	return a, cfg, nil
}

func migrateCmd(cfgPath *string) *cobra.Command {
	cmd := &cobra.Command{Use: "migrate", Short: "Database migrations"}
	cmd.AddCommand(&cobra.Command{
		Use:   "up",
		Short: "Apply migrations",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cfg, err := config.Load(*cfgPath)
			if err != nil {
				return err
			}
			a, err := app.Open(ctx, cfg)
			if err != nil {
				return err
			}
			defer a.Close()
			if err := a.Store.Migrate(ctx); err != nil {
				return err
			}
			return a.Store.EnsureDim(ctx, cfg.Embed.Dim)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "down",
		Short: "Roll back the latest migration",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cfg, err := config.Load(*cfgPath)
			if err != nil {
				return err
			}
			a, err := app.Open(ctx, cfg)
			if err != nil {
				return err
			}
			defer a.Close()
			return a.Store.MigrateDown(ctx)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show migration status",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cfg, err := config.Load(*cfgPath)
			if err != nil {
				return err
			}
			a, err := app.Open(ctx, cfg)
			if err != nil {
				return err
			}
			defer a.Close()
			st, err := a.Store.MigrationStatus(ctx)
			if err != nil {
				return err
			}
			for _, line := range st {
				fmt.Println(line)
			}
			return nil
		},
	})
	return cmd
}

func serveCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP server",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, cfg, err := loadApp(ctx, *cfgPath, true)
			if err != nil {
				return err
			}
			defer a.Close()
			log := obs.Logger(true, cfg.Obs.Level)
			metrics := obs.NewMetrics(nil)
			shutdown, err := obs.SetupTracing(ctx, cfg.Obs.OTLPEndpoint)
			if err != nil {
				return err
			}
			defer func() { _ = shutdown(context.Background()) }()
			srv := api.New(a, log, metrics)
			hs := &http.Server{
				Addr:         cfg.Server.Addr,
				Handler:      srv.Handler(),
				ReadTimeout:  cfg.Server.ReadTimeout,
				WriteTimeout: cfg.Server.WriteTimeout,
				IdleTimeout:  cfg.Server.IdleTimeout,
			}
			log.Info("listening", "addr", cfg.Server.Addr)
			return hs.ListenAndServe()
		},
	}
}

func ingestCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "ingest <path|git-url>",
		Short: "Ingest a directory or git URL",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, _, err := loadApp(ctx, *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			target := args[0]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
				res, err := a.Ingest.IngestGit(ctx, target)
				if err != nil {
					return err
				}
				fmt.Printf("indexed=%d skipped=%d failed=%d deleted=%d\n", res.Indexed, res.Skipped, res.Failed, res.Deleted)
				return nil
			}
			res, err := a.IngestPath(ctx, target)
			if err != nil {
				return err
			}
			fmt.Printf("indexed=%d skipped=%d failed=%d deleted=%d\n", res.Indexed, res.Skipped, res.Failed, res.Deleted)
			return nil
		},
	}
}

func askCmd(cfgPath *string) *cobra.Command {
	var debug bool
	cmd := &cobra.Command{
		Use:   "ask [question]",
		Short: "Ask a question against the local index",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, _, err := loadApp(ctx, *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			res, err := a.Ask(ctx, args[0])
			if err != nil {
				return err
			}
			fmt.Println(res.Answer)
			for _, c := range res.Citations {
				fmt.Printf("  [%d] %s lines %d-%d\n", c.N, c.Path, c.Lines[0], c.Lines[1])
			}
			if debug {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(res.Hits)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&debug, "debug", false, "print retrieval hits")
	return cmd
}

func reindexCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "reindex",
		Short: "Clear chunks so the next ingest rebuilds embeddings",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, _, err := loadAppDim(ctx, *cfgPath, false, false)
			if err != nil {
				return err
			}
			defer a.Close()
			return a.Reindex(ctx)
		},
	}
}

func evalCmd(cfgPath *string) *cobra.Command {
	cmd := &cobra.Command{Use: "eval", Short: "Run and gate retrieval evals"}
	var setFile, out, mode, gateCfg, format string
	run := &cobra.Command{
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
			return nil
		},
	}
	run.Flags().StringVarP(&setFile, "file", "f", "eval/set.yaml", "golden set")
	run.Flags().StringVarP(&out, "out", "o", "run.json", "output artifact")
	run.Flags().StringVar(&mode, "mode", "live", "live or replay")

	diff := &cobra.Command{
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
			fmt.Print(eval.Diff(base, head))
			return nil
		},
	}

	gate := &cobra.Command{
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
	gate.Flags().StringVar(&gateCfg, "config", "eval/cairn.eval.yaml", "gate config")

	export := &cobra.Command{
		Use:   "export",
		Short: "Export a Ragas-compatible JSONL dataset",
		RunE: func(cmd *cobra.Command, args []string) error {
			ds, err := eval.LoadDataset(setFile)
			if err != nil {
				return err
			}
			for _, c := range ds.Cases {
				row := map[string]any{"question": c.Question, "ground_truth": strings.Join(c.Expect.MustContain, " ")}
				b, _ := json.Marshal(row)
				fmt.Println(string(b))
			}
			_ = format
			return nil
		},
	}
	export.Flags().StringVarP(&setFile, "file", "f", "eval/set.yaml", "golden set")
	export.Flags().StringVar(&format, "format", "ragas-jsonl", "export format")

	cmd.AddCommand(run, diff, gate, export)
	return cmd
}

func demoCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "demo",
		Short: "Run the sample corpus, a passing eval, then a degraded failing eval",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Minute)
			defer cancel()
			a, _, err := loadApp(ctx, *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			if _, err := a.IngestPath(ctx, "examples/runbooks"); err != nil {
				return err
			}
			res, err := a.Ask(ctx, "How do I fail over the payments database?")
			if err != nil {
				return err
			}
			fmt.Println("Ask:", res.Answer)
			ds, err := eval.LoadDataset("eval/demo.yaml")
			if err != nil {
				return err
			}
			base, err := eval.Runner{App: a}.Execute(ctx, ds)
			if err != nil {
				return err
			}
			if err := os.MkdirAll("eval/runs", 0o755); err != nil {
				return err
			}
			_ = eval.WriteRun("eval/runs/demo-base.json", base)
			gate, err := eval.LoadGate("eval/demo.eval.yaml")
			if err != nil {
				return err
			}
			code, report := eval.Evaluate(base, gate, nil)
			fmt.Println("Healthy eval:")
			fmt.Print(report)
			if code != eval.ExitPass {
				return fmt.Errorf("healthy demo eval failed")
			}
			fmt.Println("Degrading retriever: switching to a mismatched embedding fingerprint.")
			a.Embed = provider.FakeEmbedder{Dim: a.Cfg.Embed.Dim, Model: "degraded-embed"}
			a.Retrieve = retrieve.Hybrid{Store: a.Store}
			bad, err := eval.Runner{App: a}.Execute(ctx, ds)
			if err != nil {
				return err
			}
			_ = eval.WriteRun("eval/runs/demo-degraded.json", bad)
			fmt.Println("Degraded eval:")
			fmt.Print(eval.Diff(base, bad))
			code, report = eval.Evaluate(bad, gate, &base)
			fmt.Print(report)
			if code == eval.ExitPass {
				return fmt.Errorf("degraded demo eval unexpectedly passed")
			}
			fmt.Println("Demo complete: healthy eval passed, degraded eval failed as expected.")
			return nil
		},
	}
}
