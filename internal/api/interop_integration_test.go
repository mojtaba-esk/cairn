//go:build integration

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/mojtaba-esk/cairn/internal/api"
	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/obs"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestOpenAICompatAskAndStream(t *testing.T) {
	ts, _ := startIndexedAPI(t, config.Default())
	body := map[string]any{
		"model": "cairn",
		"messages": []map[string]string{
			{"role": "user", "content": "How do I fail over the payments database?"},
		},
	}
	resp := postJSON(t, ts.URL+"/v1/chat/completions", "", body)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d %s", resp.StatusCode, raw)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	choices := parsed["choices"].([]any)
	msg := choices[0].(map[string]any)["message"].(map[string]any)
	if !strings.Contains(msg["content"].(string), "promote the replica") {
		t.Fatalf("content: %s", raw)
	}
	if parsed["cairn_citations"] == nil {
		t.Fatalf("missing cairn_citations: %s", raw)
	}

	streamBody := map[string]any{
		"stream": true,
		"messages": []map[string]string{
			{"role": "user", "content": "How do I fail over the payments database?"},
		},
	}
	sresp := postJSON(t, ts.URL+"/v1/chat/completions", "", streamBody)
	defer sresp.Body.Close()
	sraw, _ := io.ReadAll(sresp.Body)
	if sresp.StatusCode != 200 {
		t.Fatalf("stream status %d %s", sresp.StatusCode, sraw)
	}
	if !strings.Contains(string(sraw), "promote the replica") || !strings.Contains(string(sraw), "[DONE]") {
		t.Fatalf("stream body: %s", sraw)
	}
}

func TestScopeEnforcement(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = true
	cfg.Auth.ScopedKeys = []config.ScopedKey{
		{Key: "read-key", Scopes: []string{"read"}},
		{Key: "ingest-key", Scopes: []string{"ingest"}},
		{Key: "admin-key", Scopes: []string{"admin"}},
	}
	ts, root := startIndexedAPI(t, cfg)

	ask := postJSON(t, ts.URL+"/v1/ask", "read-key", map[string]string{"question": "How do I fail over the payments database?"})
	defer ask.Body.Close()
	if ask.StatusCode != 200 {
		b, _ := io.ReadAll(ask.Body)
		t.Fatalf("read ask: %d %s", ask.StatusCode, b)
	}

	denied := postJSON(t, ts.URL+"/v1/sources", "read-key", map[string]string{"kind": "dir", "uri": filepath.Join(root, "examples/runbooks")})
	defer denied.Body.Close()
	if denied.StatusCode != 403 {
		b, _ := io.ReadAll(denied.Body)
		t.Fatalf("read key ingest status %d %s", denied.StatusCode, b)
	}

	noRead := postJSON(t, ts.URL+"/v1/chat/completions", "ingest-key", map[string]any{
		"messages": []map[string]string{{"role": "user", "content": "hello"}},
	})
	defer noRead.Body.Close()
	if noRead.StatusCode != 403 {
		b, _ := io.ReadAll(noRead.Body)
		t.Fatalf("ingest key chat status %d %s", noRead.StatusCode, b)
	}

	mcpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2026-07-28","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`))
	mcpReq.Header.Set("Content-Type", "application/json")
	mcpReq.Header.Set("Authorization", "Bearer ingest-key")
	mcpResp, err := http.DefaultClient.Do(mcpReq)
	if err != nil {
		t.Fatal(err)
	}
	defer mcpResp.Body.Close()
	if mcpResp.StatusCode != 403 {
		b, _ := io.ReadAll(mcpResp.Body)
		t.Fatalf("ingest key mcp status %d %s", mcpResp.StatusCode, b)
	}

	admin := postJSON(t, ts.URL+"/v1/sources", "admin-key", map[string]string{"kind": "dir", "uri": filepath.Join(root, "examples/runbooks")})
	defer admin.Body.Close()
	if admin.StatusCode != 201 {
		b, _ := io.ReadAll(admin.Body)
		t.Fatalf("admin create source: %d %s", admin.StatusCode, b)
	}

	unauth := postJSON(t, ts.URL+"/v1/ask", "", map[string]string{"question": "x"})
	defer unauth.Body.Close()
	if unauth.StatusCode != 401 {
		t.Fatalf("missing key status %d", unauth.StatusCode)
	}
}

func startIndexedAPI(t *testing.T, cfg config.Config) (*httptest.Server, string) {
	t.Helper()
	ctx := context.Background()
	cfg.Database.URL = testdb.URL(t)
	a, err := app.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	if err := a.Store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.EnsureDim(ctx, cfg.Embed.Dim); err != nil {
		t.Fatal(err)
	}
	root := filepath.Clean("../..")
	if _, err := a.IngestPath(ctx, filepath.Join(root, "examples/runbooks")); err != nil {
		t.Fatal(err)
	}
	srv := api.New(a, obs.Logger(false, "error"), obs.NewMetrics(prometheus.NewRegistry()))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, root
}

func postJSON(t *testing.T, url, key string, body any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
