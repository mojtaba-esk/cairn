package capture

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mojtaba-esk/cairn/internal/ssrf"
)

// Request describes one capture invocation.
type Request struct {
	System         string
	Version        string
	Symptom        string
	Resolution     string
	Severity       string
	Since          time.Time
	Until          time.Time
	MaxBytes       int
	MaxRawBytes    int64
	LogFiles       []string
	ComposeFile    string
	ComposeProject string
	ComposeSvcs    []string
	KubeNS         string
	KubeSelector   string
	Kubeconfig     string
	JournalUnits   []string
	PromURL        string
	PromQueries    []string
	ConfigDiffs    []string
}

// Collector gathers raw evidence. Each source is optional.
type Collector struct {
	Guard ssrf.Guard
	Run   func(ctx context.Context, name string, args ...string) ([]byte, error)
	HTTP  *http.Client
}

func (c Collector) run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if c.Run != nil {
		return c.Run(ctx, name, args...)
	}
	switch name {
	case "docker", "kubectl", "journalctl":
	default:
		return nil, fmt.Errorf("refusing to run unexpected capture command %q", name)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, truncate(string(out), 200))
	}
	return out, nil
}

// Collect gathers lines and metric summaries. Missing optional tools fail with a remedy.
func (c Collector) Collect(ctx context.Context, req Request) ([]Line, []MetricSummary, error) {
	if req.Until.IsZero() {
		req.Until = time.Now().UTC()
	}
	if req.Since.IsZero() {
		req.Since = req.Until.Add(-1 * time.Hour)
	}
	if !req.Until.After(req.Since) {
		return nil, nil, fmt.Errorf("capture window is empty; set --since before --until")
	}
	if req.Until.Sub(req.Since) > 24*time.Hour {
		return nil, nil, fmt.Errorf("capture window exceeds 24h; narrow --since/--until")
	}
	if req.MaxRawBytes <= 0 {
		req.MaxRawBytes = 8 << 20
	}
	var lines []Line
	var used int64
	add := func(src string, raw []byte) error {
		used += int64(len(raw))
		if used > req.MaxRawBytes {
			return fmt.Errorf("raw capture exceeded %d bytes; narrow the window or sources", req.MaxRawBytes)
		}
		parsed, err := ParseLogs(src, string(raw))
		if err != nil {
			return err
		}
		lines = append(lines, parsed...)
		return nil
	}
	for _, path := range req.LogFiles {
		remain := req.MaxRawBytes - used
		if remain <= 0 {
			return nil, nil, fmt.Errorf("raw capture exceeded %d bytes; narrow the window or sources", req.MaxRawBytes)
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, nil, fmt.Errorf("open log file: %w", err)
		}
		raw, err := io.ReadAll(io.LimitReader(f, remain+1))
		_ = f.Close()
		if err != nil {
			return nil, nil, err
		}
		if err := add(path, raw); err != nil {
			return nil, nil, err
		}
	}
	if req.ComposeFile != "" {
		args := []string{"compose"}
		if req.ComposeProject != "" {
			args = append(args, "-p", req.ComposeProject)
		}
		args = append(args, "-f", req.ComposeFile, "logs", "--no-color", "--timestamps", "--since", req.Since.Format(time.RFC3339), "--until", req.Until.Format(time.RFC3339))
		args = append(args, req.ComposeSvcs...)
		out, err := c.run(ctx, "docker", args...)
		if err != nil {
			return nil, nil, fmt.Errorf("docker compose logs: %w; install Docker and check the compose file", err)
		}
		if err := add("compose", out); err != nil {
			return nil, nil, err
		}
	}
	if req.KubeNS != "" {
		kargs := []string{}
		if req.Kubeconfig != "" {
			kargs = append(kargs, "--kubeconfig", req.Kubeconfig)
		}
		logArgs := append(append([]string{}, kargs...), "logs", "-n", req.KubeNS, "--timestamps", "--since-time="+req.Since.Format(time.RFC3339))
		if req.KubeSelector != "" {
			logArgs = append(logArgs, "-l", req.KubeSelector)
		} else {
			logArgs = append(logArgs, "--all-pods")
		}
		out, err := c.run(ctx, "kubectl", logArgs...)
		if err != nil {
			return nil, nil, fmt.Errorf("kubectl logs: %w; install kubectl and use a read-only kubeconfig", err)
		}
		if err := add("kubernetes", out); err != nil {
			return nil, nil, err
		}
		evArgs := append(append([]string{}, kargs...), "get", "events", "-n", req.KubeNS, "--sort-by=.lastTimestamp")
		ev, err := c.run(ctx, "kubectl", evArgs...)
		if err != nil {
			return nil, nil, fmt.Errorf("kubectl events: %w", err)
		}
		if err := add("kubernetes-events", ev); err != nil {
			return nil, nil, err
		}
	}
	for _, unit := range req.JournalUnits {
		out, err := c.run(ctx, "journalctl", "-u", unit, "--since", req.Since.Format("2006-01-02 15:04:05"), "--until", req.Until.Format("2006-01-02 15:04:05"), "--no-pager", "-o", "short-iso")
		if err != nil {
			return nil, nil, fmt.Errorf("journalctl: %w; install systemd journalctl or pass --log-file", err)
		}
		if err := add("journal:"+unit, out); err != nil {
			return nil, nil, err
		}
	}
	var metrics []MetricSummary
	if req.PromURL != "" {
		ms, err := c.prom(ctx, req)
		if err != nil {
			return nil, nil, err
		}
		metrics = ms
	}
	if len(lines) == 0 && len(metrics) == 0 {
		return nil, nil, fmt.Errorf("no capture sources produced data; pass --log-file, --compose, --kube-namespace, --journal-unit, or --prom-url")
	}
	return lines, metrics, nil
}

func (c Collector) prom(ctx context.Context, req Request) ([]MetricSummary, error) {
	if _, err := c.Guard.CheckURL(ctx, req.PromURL); err != nil {
		return nil, fmt.Errorf("prometheus url: %w", err)
	}
	client := c.HTTP
	if client == nil {
		client = c.Guard.HTTPClient()
	}
	var out []MetricSummary
	for i, q := range req.PromQueries {
		if i >= 16 {
			break
		}
		u, err := url.Parse(strings.TrimRight(req.PromURL, "/") + "/api/v1/query")
		if err != nil {
			return nil, err
		}
		vals := u.Query()
		vals.Set("query", q)
		vals.Set("time", req.Until.Format(time.RFC3339))
		u.RawQuery = vals.Encode()
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(httpReq)
		if err != nil {
			return nil, fmt.Errorf("prometheus query: %w", err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("prometheus query status %d", resp.StatusCode)
		}
		var parsed struct {
			Data struct {
				Result []struct {
					Value []any `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("prometheus decode: %w", err)
		}
		series := len(parsed.Data.Result)
		if series > 32 {
			series = 32
		}
		out = append(out, MetricSummary{Query: q, Series: series, Points: series, Note: "instant query, series capped at 32"})
	}
	return out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// WriteFiles writes markdown and optional JSON sidecar after a final redaction pass.
func WriteFiles(mdPath, jsonPath string, snap Snapshot) error {
	if err := os.MkdirAll(filepath.Dir(mdPath), 0o750); err != nil && filepath.Dir(mdPath) != "." {
		return err
	}
	redacted, _ := Redact(snap.Markdown)
	if err := os.WriteFile(mdPath, []byte(redacted), 0o600); err != nil {
		return err
	}
	if jsonPath == "" {
		return nil
	}
	b, err := SidecarJSON(snap)
	if err != nil {
		return err
	}
	redJSON, _ := Redact(string(b))
	return os.WriteFile(jsonPath, []byte(redJSON), 0o600)
}
