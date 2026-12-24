// Command cairn is the Cairn CLI and server entrypoint.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/mojtaba-esk/cairn/internal/api"
	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/cairnmcp"
	"github.com/mojtaba-esk/cairn/internal/capture"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/console"
	"github.com/mojtaba-esk/cairn/internal/doctor"
	"github.com/mojtaba-esk/cairn/internal/eval"
	"github.com/mojtaba-esk/cairn/internal/obs"
	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/retrieve"
	"github.com/mojtaba-esk/cairn/internal/ssrf"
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
		Use:              "cairn",
		Short:            "Self-hosted RAG server with a built-in eval gate",
		SilenceUsage:     true,
		SilenceErrors:    true,
		TraverseChildren: true,
	}
	cmd.PersistentFlags().StringVarP(&cfgPath, "config", "c", "cairn.yaml", "config file")

	cmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println(version.Version)
		},
	})
	cmd.AddCommand(initCmd(&cfgPath))
	cmd.AddCommand(migrateCmd(&cfgPath))
	cmd.AddCommand(serveCmd(&cfgPath))
	cmd.AddCommand(ingestCmd(&cfgPath))
	cmd.AddCommand(askCmd(&cfgPath))
	cmd.AddCommand(reindexCmd(&cfgPath))
	cmd.AddCommand(evalCmd(&cfgPath))
	cmd.AddCommand(demoCmd(&cfgPath))
	cmd.AddCommand(doctorCmd(&cfgPath))
	cmd.AddCommand(captureCmd(&cfgPath))
	cmd.AddCommand(mcpCmd(&cfgPath))
	cmd.AddCommand(auditCmd(&cfgPath))
	cmd.AddCommand(consoleCmd(&cfgPath))
	cmd.AddCommand(webCmd(&cfgPath))
	return cmd
}

func mcpCmd(cfgPath *string) *cobra.Command {
	var httpAddr string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run a read-only MCP server over stdio or Streamable HTTP",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, cfg, err := loadApp(ctx, *cfgPath, true)
			if err != nil {
				return err
			}
			defer a.Close()
			if httpAddr == "" {
				return cairnmcp.New(a).RunStdio(ctx)
			}
			mux := http.NewServeMux()
			apiSrv := api.New(a, obs.Logger(true, cfg.Obs.Level), obs.NewMetrics(nil))
			mux.Handle("/mcp", apiSrv.Handler())
			mux.Handle("/mcp/", apiSrv.Handler())
			mux.Handle("/healthz", apiSrv.Handler())
			hs := &http.Server{
				Addr:         httpAddr,
				Handler:      mux,
				ReadTimeout:  cfg.Server.ReadTimeout,
				WriteTimeout: cfg.Server.WriteTimeout,
				IdleTimeout:  cfg.Server.IdleTimeout,
			}
			return hs.ListenAndServe()
		},
	}
	cmd.Flags().StringVar(&httpAddr, "http", "", "serve Streamable HTTP on this address instead of stdio")
	return cmd
}

func doctorCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check config, Postgres, providers, and embedding dimension",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(*cfgPath)
			if err != nil {
				return err
			}
			rep := doctor.Run(cmd.Context(), cfg)
			fmt.Print(doctor.Format(rep))
			if rep.Failed() {
				return fmt.Errorf("doctor found problems")
			}
			return nil
		},
	}
}

func captureCmd(cfgPath *string) *cobra.Command {
	var req capture.Request
	var out, sidecar string
	var ingest bool
	var since, until string
	cmd := &cobra.Command{
		Use:   "capture",
		Short: "Write a bounded, redacted incident snapshot",
		RunE: func(cmd *cobra.Command, args []string) error {
			if out == "" {
				return fmt.Errorf("capture requires --out")
			}
			var err error
			if since != "" {
				req.Since, err = time.Parse(time.RFC3339, since)
				if err != nil {
					return fmt.Errorf("parse --since: %w", err)
				}
			}
			if until != "" {
				req.Until, err = time.Parse(time.RFC3339, until)
				if err != nil {
					return fmt.Errorf("parse --until: %w", err)
				}
			}
			col := capture.Collector{Guard: ssrf.Guard{AllowPrivate: true}}
			lines, metrics, err := col.Collect(cmd.Context(), req)
			if err != nil {
				return err
			}
			snap, err := capture.Build(capture.BuildOptions{
				Meta: capture.Meta{
					System:     req.System,
					Version:    req.Version,
					WindowFrom: req.Since,
					WindowTo:   req.Until,
					Symptom:    req.Symptom,
					Resolution: req.Resolution,
					Severity:   req.Severity,
					Tool:       "cairn " + version.Version,
					CapturedAt: time.Now().UTC(),
				},
				Lines:       lines,
				Metrics:     metrics,
				ConfigDiffs: req.ConfigDiffs,
				MaxBytes:    req.MaxBytes,
			})
			if err != nil {
				return err
			}
			if err := capture.WriteFiles(out, sidecar, snap); err != nil {
				return err
			}
			fmt.Printf("wrote %s (%d bytes, redactions=%d)\n", out, snap.Bytes, snap.Redactions.Total())
			if !ingest {
				return nil
			}
			a, _, err := loadApp(cmd.Context(), *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			ingestDir, err := snapshotIngestDir(out)
			if err != nil {
				return err
			}
			res, err := a.IngestPath(cmd.Context(), ingestDir)
			if err != nil {
				return err
			}
			fmt.Printf("ingested indexed=%d skipped=%d failed=%d\n", res.Indexed, res.Skipped, res.Failed)
			return nil
		},
	}
	cmd.Flags().StringVar(&out, "out", "", "snapshot markdown path")
	cmd.Flags().StringVar(&sidecar, "json", "", "optional JSON sidecar path")
	cmd.Flags().BoolVar(&ingest, "ingest", false, "ingest the snapshot directory after writing")
	cmd.Flags().StringVar(&req.System, "system", "unknown", "system name")
	cmd.Flags().StringVar(&req.Version, "system-version", "", "system version")
	cmd.Flags().StringVar(&req.Symptom, "symptom", "", "operator symptom")
	cmd.Flags().StringVar(&req.Resolution, "resolution", "", "resolution notes")
	cmd.Flags().StringVar(&req.Severity, "severity", "", "severity")
	cmd.Flags().StringVar(&since, "since", "", "window start RFC3339")
	cmd.Flags().StringVar(&until, "until", "", "window end RFC3339")
	cmd.Flags().IntVar(&req.MaxBytes, "max-bytes", 256<<10, "snapshot size budget")
	cmd.Flags().StringSliceVar(&req.LogFiles, "log-file", nil, "plain log file")
	cmd.Flags().StringVar(&req.ComposeFile, "compose", "", "docker compose file")
	cmd.Flags().StringVar(&req.ComposeProject, "compose-project", "", "docker compose project name")
	cmd.Flags().StringSliceVar(&req.ComposeSvcs, "compose-service", nil, "compose service filter")
	cmd.Flags().StringVar(&req.KubeNS, "kube-namespace", "", "kubernetes namespace")
	cmd.Flags().StringVar(&req.KubeSelector, "kube-selector", "", "pod label selector")
	cmd.Flags().StringVar(&req.Kubeconfig, "kubeconfig", "", "kubeconfig path")
	cmd.Flags().StringSliceVar(&req.JournalUnits, "journal-unit", nil, "journalctl unit")
	cmd.Flags().StringVar(&req.PromURL, "prom-url", "", "Prometheus base URL")
	cmd.Flags().StringSliceVar(&req.PromQueries, "prom-query", nil, "PromQL instant query")
	cmd.Flags().StringSliceVar(&req.ConfigDiffs, "config-diff", nil, "config diff text")
	return cmd
}

func snapshotIngestDir(out string) (string, error) {
	base := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
	if base == "" || base == "." {
		base = "snapshot"
	}
	dir := filepath.Join(filepath.Dir(out), base+"-ingest")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	body, err := os.ReadFile(out)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, filepath.Base(out))
	if err := os.WriteFile(dst, body, 0o600); err != nil {
		return "", err
	}
	return dir, nil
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
	var ui bool
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP server",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServe(cmd, *cfgPath, ui)
		},
	}
	cmd.Flags().BoolVar(&ui, "ui", false, "serve the web UI at /ui")
	return cmd
}

func webCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "web",
		Short: "Run the HTTP server with the web UI enabled",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServe(cmd, *cfgPath, true)
		},
	}
}

func consoleCmd(cfgPath *string) *cobra.Command {
	var debug bool
	cmd := &cobra.Command{
		Use:   "console",
		Short: "Start an interactive ask/ingest console",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, _, err := loadApp(ctx, *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			if err := a.Store.InterruptRunning(ctx); err != nil {
				return err
			}
			sess := console.Session{App: a, In: os.Stdin, Out: os.Stdout, Debug: debug}
			return sess.Run(ctx)
		},
	}
	cmd.Flags().BoolVar(&debug, "debug", false, "print retrieval hits after each answer")
	return cmd
}

func runServe(cmd *cobra.Command, cfgPath string, ui bool) error {
	ctx := cmd.Context()
	a, cfg, err := loadApp(ctx, cfgPath, true)
	if err != nil {
		return err
	}
	defer a.Close()
	if ui {
		a.Cfg.Server.UIEnabled = true
		cfg.Server.UIEnabled = true
	}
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
	if err := a.Store.InterruptRunning(ctx); err != nil {
		return err
	}
	log.Info("listening", "addr", cfg.Server.Addr)
	if cfg.Server.UIEnabled {
		host := cfg.Server.Addr
		if strings.HasPrefix(host, ":") {
			host = "127.0.0.1" + host
		}
		log.Info("web UI", "url", "http://"+host+"/ui")
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- hs.ListenAndServe()
	}()
	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-sigCtx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		log.Info("shutting down")
		return hs.Shutdown(shutCtx)
	}
}

func initCmd(cfgPath *string) *cobra.Command {
	var provider string
	var force, nonInteractive bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write a starter cairn.yaml",
		RunE: func(cmd *cobra.Command, args []string) error {
			return config.Init(config.InitOptions{
				Path:           *cfgPath,
				Provider:       provider,
				Force:          force,
				NonInteractive: nonInteractive || provider != "",
			})
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "fake, ollama, openai, anthropic, or opencode")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing config")
	cmd.Flags().BoolVar(&nonInteractive, "non-interactive", false, "do not prompt")
	return cmd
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
			if err := a.Store.InterruptRunning(ctx); err != nil {
				return err
			}
			target := args[0]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
				res, err := a.Ingest.IngestGit(ctx, target)
				if err != nil {
					return err
				}
				fmt.Printf("indexed=%d skipped=%d failed=%d deleted=%d ignored=%d binary=%d formats=%v\n", res.Indexed, res.Skipped, res.Failed, res.Deleted, res.Ignored, res.Binary, res.ByExt)
				return nil
			}
			res, err := a.IngestPath(ctx, target)
			if err != nil {
				return err
			}
			fmt.Printf("indexed=%d skipped=%d failed=%d deleted=%d ignored=%d binary=%d formats=%v\n", res.Indexed, res.Skipped, res.Failed, res.Deleted, res.Ignored, res.Binary, res.ByExt)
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
			if err := a.Reindex(ctx); err != nil {
				return err
			}
			return a.Store.Audit(ctx, "cli", "reindex", "chunks")
		},
	}
}

func auditCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "audit",
		Short: "Print recent ingest and admin audit events (no document contents)",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, _, err := loadApp(ctx, *cfgPath, false)
			if err != nil {
				return err
			}
			defer a.Close()
			events, err := a.Store.ListAudit(ctx, 50)
			if err != nil {
				return err
			}
			for _, e := range events {
				fmt.Printf("%s actor=%s action=%s target=%s\n", e.At.UTC().Format(time.RFC3339), e.Actor, e.Action, e.Target)
			}
			return nil
		},
	}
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
