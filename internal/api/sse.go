package api

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ssePingEvery is short enough for Firefox, which drops idle event streams.
var ssePingEvery = 3 * time.Second

type sseStream struct {
	w  http.ResponseWriter
	rc *http.ResponseController
	mu sync.Mutex
}

func newSSEStream(w http.ResponseWriter) *sseStream {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	s := &sseStream{w: w, rc: http.NewResponseController(w)}
	_ = s.rc.SetWriteDeadline(time.Time{})
	return s
}

func (s *sseStream) flush() {
	_ = s.rc.Flush()
}

func (s *sseStream) event(name, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, data)
	s.flush()
}

func (s *sseStream) data(payload string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = fmt.Fprintf(s.w, "data: %s\n\n", payload)
	s.flush()
}

func (s *sseStream) comment(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = fmt.Fprintf(s.w, ": %s\n\n", text)
	s.flush()
}

// keepAlive writes SSE comments until stop is called or ctx ends.
// The caller must invoke the returned stop function.
func (s *sseStream) keepAlive(ctx context.Context) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	every := ssePingEvery
	var once sync.Once
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-t.C:
				s.comment("ping")
			}
		}
	}()
	return func() {
		once.Do(func() { close(stop) })
		<-done
	}
}
