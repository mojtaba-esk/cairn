package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRateLimiterRejectsBurst(t *testing.T) {
	t.Parallel()
	lim := newRateLimiter(1)
	if !lim.allow("k") {
		t.Fatal("first request should pass")
	}
	if lim.allow("k") {
		t.Fatal("second immediate request should be limited")
	}
	if !lim.allow("other") {
		t.Fatal("other key has its own bucket")
	}
}

func TestRateLimiterRefills(t *testing.T) {
	t.Parallel()
	lim := newRateLimiter(50)
	for i := 0; i < 50; i++ {
		if !lim.allow("k") {
			t.Fatalf("request %d should pass", i)
		}
	}
	if lim.allow("k") {
		t.Fatal("bucket should be empty")
	}
	time.Sleep(40 * time.Millisecond)
	if !lim.allow("k") {
		t.Fatal("bucket should refill")
	}
}

func TestRequestLogOmitsBody(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	s := &Server{Log: log, mux: http.NewServeMux()}
	s.mux.HandleFunc("POST /v1/search", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := s.logReq(s.mux)
	req := httptest.NewRequest(http.MethodPost, "/v1/search", strings.NewReader(`{"query":"UNIQUE_DOCUMENT_TOKEN_xyz"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if strings.Contains(buf.String(), "UNIQUE_DOCUMENT_TOKEN_xyz") {
		t.Fatalf("log leaked body: %s", buf.String())
	}
}
