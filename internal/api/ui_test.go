package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/obs"
)

func TestUIDisabledByDefault(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	s := New(&app.App{Cfg: cfg}, obs.Logger(false, "error"), nil)
	req := httptest.NewRequest(http.MethodGet, "/ui", nil)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status %d", rr.Code)
	}
}

func TestUIEnabledServesPageAndEval(t *testing.T) {
	cfg := config.Default()
	cfg.Server.UIEnabled = true
	s := New(&app.App{Cfg: cfg}, obs.Logger(false, "error"), nil)
	req := httptest.NewRequest(http.MethodGet, "/ui", nil)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "Cairn debug") {
		t.Fatalf("%d %s", rr.Code, rr.Body.String())
	}
	dir := t.TempDir()
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join("eval", "runs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("eval", "runs", "latest.json"), []byte(`{"dataset":"t"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/ui/last-eval", nil)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"dataset":"t"`) {
		t.Fatalf("%d %s", rr.Code, rr.Body.String())
	}
}
