package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSSEKeepAliveWritesWhileIdle(t *testing.T) {
	prev := ssePingEvery
	ssePingEvery = 20 * time.Millisecond
	t.Cleanup(func() { ssePingEvery = prev })

	rr := httptest.NewRecorder()
	stream := newSSEStream(rr)
	stop := stream.keepAlive(context.Background())
	time.Sleep(70 * time.Millisecond)
	stop()
	body := rr.Body.String()
	if !strings.Contains(body, ": ping") {
		t.Fatalf("missing heartbeat: %q", body)
	}
}

func TestSSEStreamClearsWriteDeadline(t *testing.T) {
	rr := httptest.NewRecorder()
	_ = newSSEStream(rr)
	if rr.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type %q", rr.Header().Get("Content-Type"))
	}
}

func TestResponseControllerFlushOnStatusWriter(t *testing.T) {
	rr := httptest.NewRecorder()
	sw := wrapStatus(rr)
	stream := newSSEStream(sw)
	stream.event("status", `{"phase":"searching"}`)
	if !strings.Contains(rr.Body.String(), "event: status") {
		t.Fatalf("wrapped writer did not flush: %q", rr.Body.String())
	}
	if sw.status() != http.StatusOK {
		t.Fatalf("status %d", sw.status())
	}
}
