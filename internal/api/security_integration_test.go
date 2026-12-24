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
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/mojtaba-esk/cairn/internal/api"
	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/obs"
	"github.com/mojtaba-esk/cairn/internal/testdb"
)

func TestRateLimitHTTPAndKeyRotation(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.URL = testdb.URL(t)
	cfg.Auth.Enabled = true
	cfg.Auth.Keys = []string{"old-secret-key"}
	cfg.Auth.RateRPS = 1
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
	srv := api.New(a, obs.Logger(false, "error"), obs.NewMetrics(prometheus.NewRegistry()))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	do := func(key string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/search", bytes.NewReader([]byte(`{"query":"failover"}`)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if code := do("old-secret-key"); code != http.StatusOK {
		t.Fatalf("first authed search %d", code)
	}
	if code := do("old-secret-key"); code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", code)
	}

	cfg.Auth.Keys = []string{"new-secret-key"}
	cfg.Auth.RateRPS = 20
	a.Cfg = cfg
	rotated := api.New(a, obs.Logger(false, "error"), obs.NewMetrics(prometheus.NewRegistry()))
	ts2 := httptest.NewServer(rotated.Handler())
	t.Cleanup(ts2.Close)
	req, _ := http.NewRequest(http.MethodPost, ts2.URL+"/v1/search", bytes.NewReader([]byte(`{"query":"failover"}`)))
	req.Header.Set("Authorization", "Bearer old-secret-key")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("rotated-out key still accepted: %d", res.StatusCode)
	}
	req2, _ := http.NewRequest(http.MethodPost, ts2.URL+"/v1/search", bytes.NewReader([]byte(`{"query":"failover"}`)))
	req2.Header.Set("Authorization", "Bearer new-secret-key")
	req2.Header.Set("Content-Type", "application/json")
	res2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		var body map[string]any
		_ = json.NewDecoder(res2.Body).Decode(&body)
		t.Fatalf("new key rejected: %d %+v", res2.StatusCode, body)
	}
}

func TestHTTPDirSourceJail(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.Database.URL = testdb.URL(t)
	root := filepath.Clean("../..")
	cfg.Ingest.AllowedRoots = []string{root}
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
	srv := api.New(a, obs.Logger(false, "error"), obs.NewMetrics(prometheus.NewRegistry()))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	denied := postJSON(t, ts.URL+"/v1/sources", "", map[string]string{"kind": "dir", "uri": "/etc"})
	defer denied.Body.Close()
	if denied.StatusCode != http.StatusBadRequest {
		b, _ := io.ReadAll(denied.Body)
		t.Fatalf("outside root status %d %s", denied.StatusCode, b)
	}

	ok := postJSON(t, ts.URL+"/v1/sources", "", map[string]string{"kind": "dir", "uri": filepath.Join(root, "examples/runbooks")})
	defer ok.Body.Close()
	if ok.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(ok.Body)
		t.Fatalf("allowed root status %d %s", ok.StatusCode, b)
	}

	badKind := postJSON(t, ts.URL+"/v1/sources", "", map[string]string{"kind": "upload", "uri": "x"})
	defer badKind.Body.Close()
	if badKind.StatusCode != http.StatusBadRequest {
		t.Fatalf("kind status %d", badKind.StatusCode)
	}
}
