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
	req = httptest.NewRequest(http.MethodGet, "/ui/app.js", nil)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("asset status %d", rr.Code)
	}
}

func TestUIEnabledServesPageAndEval(t *testing.T) {
	cfg := config.Default()
	cfg.Server.UIEnabled = true
	s := New(&app.App{Cfg: cfg}, obs.Logger(false, "error"), nil)
	req := httptest.NewRequest(http.MethodGet, "/ui", nil)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "Ask Cairn") || !strings.Contains(rr.Body.String(), "/ui/app.js") || !strings.Contains(rr.Body.String(), `id="stop"`) || !strings.Contains(rr.Body.String(), `id="new-chat"`) || !strings.Contains(rr.Body.String(), `id="provider"`) || !strings.Contains(rr.Body.String(), `id="model"`) {
		t.Fatalf("%d %s", rr.Code, rr.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/ui/app.js", nil)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "renderMarkdown") || !strings.Contains(rr.Body.String(), "Enter") || !strings.Contains(rr.Body.String(), "input stream") || !strings.Contains(rr.Body.String(), "AbortController") || !strings.Contains(rr.Body.String(), "sessionStorage") || !strings.Contains(rr.Body.String(), "chatHistory") || !strings.Contains(rr.Body.String(), "newChat") || !strings.Contains(rr.Body.String(), "recallPrompt") || !strings.Contains(rr.Body.String(), "ArrowUp") || !strings.Contains(rr.Body.String(), "/v1/chat") || !strings.Contains(rr.Body.String(), "loadChatCatalog") || !strings.Contains(rr.Body.String(), "ready(saved.provider)") {
		t.Fatalf("app.js %d %s", rr.Code, rr.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/ui/app.css", nil)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `data-theme="dark"`) {
		t.Fatalf("app.css %d %s", rr.Code, rr.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rr = httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/ui" {
		t.Fatalf("root redirect %d %s", rr.Code, rr.Header().Get("Location"))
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
