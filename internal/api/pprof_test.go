package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/obs"
)

func TestPprofDisabledByDefault(t *testing.T) {
	t.Parallel()
	s := New(&app.App{Cfg: config.Default()}, obs.Logger(false, "error"), nil)
	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status %d", rr.Code)
	}
}

func TestPprofEnabledRequiresAuth(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Obs.PprofEnabled = true
	s := New(&app.App{Cfg: cfg}, obs.Logger(false, "error"), nil)
	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated pprof status %d", rr.Code)
	}

	cfg.Auth.Enabled = true
	cfg.Auth.Keys = []string{"admin-secret"}
	s = New(&app.App{Cfg: cfg}, obs.Logger(false, "error"), nil)
	req = httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	req.Header.Set("Authorization", "Bearer admin-secret")
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("status %d", rr.Code)
	}
}
