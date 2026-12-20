// Package api exposes the Cairn REST API, middleware, and health endpoints.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/cairnmcp"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/obs"
	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/store"
)

// Server is the HTTP front-end.
type Server struct {
	App       *app.App
	Log       *slog.Logger
	Metrics   *obs.Metrics
	mux       *http.ServeMux
	limit     *rateLimiter
	ingestSem chan struct{}
}

// New constructs a server and registers routes.
func New(a *app.App, log *slog.Logger, metrics *obs.Metrics) *Server {
	n := a.Cfg.Server.MaxConcurrent
	if n <= 0 {
		n = 2
	}
	s := &Server{
		App:       a,
		Log:       log,
		Metrics:   metrics,
		mux:       http.NewServeMux(),
		limit:     newRateLimiter(a.Cfg.Auth.RateRPS),
		ingestSem: make(chan struct{}, n),
	}
	if a.Store != nil {
		var stale []string
		for i := 0; i < 256; i++ {
			stale = append(stale, fmt.Sprintf("config-%d", i), fmt.Sprintf("scoped-%d", i))
		}
		_ = a.Store.DeleteNamedAPIKeys(context.Background(), stale)
		for i, k := range a.Cfg.Auth.Keys {
			_ = a.Store.InsertAPIKey(context.Background(), fmt.Sprintf("config-%d", i), HashKey(k))
		}
		for i, sk := range a.Cfg.Auth.ScopedKeys {
			_ = a.Store.InsertAPIKeyScoped(context.Background(), fmt.Sprintf("scoped-%d", i), HashKey(sk.Key), sk.Scopes)
		}
	}
	s.routes()
	return s
}

// Handler returns the root handler with middleware.
func (s *Server) Handler() http.Handler {
	return s.recoverer(s.requestID(s.logReq(s.metrics(s.auth(s.timeout(s.bodyLimit(s.mux)))))))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /readyz", s.readyz)
	s.mux.Handle("GET /metrics", promhttp.Handler())
	s.mux.HandleFunc("GET /v1/sources", s.listSources)
	s.mux.HandleFunc("POST /v1/sources", s.createSource)
	s.mux.HandleFunc("DELETE /v1/sources/{id}", s.deleteSource)
	s.mux.HandleFunc("POST /v1/sources/{id}/ingest", s.ingestSource)
	s.mux.HandleFunc("GET /v1/ingest/runs/{id}", s.getRun)
	s.mux.HandleFunc("POST /v1/search", s.search)
	s.mux.HandleFunc("POST /v1/ask", s.ask)
	s.mux.HandleFunc("POST /v1/chat/completions", s.chatCompletions)
	mcpHandler := cairnmcp.New(s.App).HTTPHandler()
	s.mux.Handle("/mcp", mcpHandler)
	s.mux.Handle("/mcp/", mcpHandler)
	s.registerUI()
	s.registerPprof()
}

func (s *Server) registerPprof() {
	if s.App == nil || !s.App.Cfg.Obs.PprofEnabled {
		return
	}
	s.mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	s.mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	s.mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	s.mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	s.mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	s.mux.Handle("GET /debug/pprof/heap", pprof.Handler("heap"))
	s.mux.Handle("GET /debug/pprof/goroutine", pprof.Handler("goroutine"))
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Ready(r.Context()); err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "not ready", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	srcs, err := s.App.Store.ListSources(r.Context())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "list sources", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": srcs})
}

func (s *Server) createSource(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind string `json:"kind"`
		URI  string `json:"uri"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid json", err.Error())
		return
	}
	if body.Kind == "" || body.URI == "" {
		writeProblem(w, http.StatusBadRequest, "invalid source", "kind and uri are required")
		return
	}
	src, err := s.App.Store.UpsertSource(r.Context(), body.Kind, body.URI, s.App.Embed.Fingerprint())
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "create source", err.Error())
		return
	}
	_ = s.App.Store.Audit(r.Context(), actorFrom(r.Context()), "create_source", src.ID.String())
	writeJSON(w, http.StatusCreated, src)
}

func (s *Server) deleteSource(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id", err.Error())
		return
	}
	if err := s.App.Store.DeleteSource(r.Context(), id); err != nil {
		writeProblem(w, http.StatusInternalServerError, "delete source", err.Error())
		return
	}
	_ = s.App.Store.Audit(r.Context(), actorFrom(r.Context()), "delete_source", id.String())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ingestSource(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id", err.Error())
		return
	}
	src, err := s.App.Store.GetSource(r.Context(), id)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "source not found", err.Error())
		return
	}
	select {
	case s.ingestSem <- struct{}{}:
	default:
		writeProblem(w, http.StatusTooManyRequests, "busy", "max concurrent ingests reached")
		return
	}
	run, err := s.App.Store.CreateRun(r.Context(), src.ID)
	if err != nil {
		<-s.ingestSem
		writeProblem(w, http.StatusInternalServerError, "create run", err.Error())
		return
	}
	_ = s.App.Store.Audit(r.Context(), actorFrom(r.Context()), "ingest", src.URI)
	go s.runIngest(context.WithoutCancel(r.Context()), src, run, actorFrom(r.Context()))
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": run.ID.String()})
}

func (s *Server) runIngest(ctx context.Context, src store.Source, run store.IngestRun, actor string) {
	defer func() { <-s.ingestSem }()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	start := time.Now()
	pipe := s.App.Ingest
	pipe.Actor = actor
	var ingestErr error
	switch src.Kind {
	case "git":
		_, ingestErr = pipe.IngestGit(ctx, src.URI)
	default:
		_, ingestErr = pipe.IngestPath(ctx, src.URI)
	}
	if s.Metrics != nil {
		s.Metrics.IngestDuration.Observe(time.Since(start).Seconds())
	}
	status := "succeeded"
	msg := ""
	if ingestErr != nil {
		status = "failed"
		msg = ingestErr.Error()
	}
	_ = s.App.Store.FinishRun(ctx, run.ID, status, msg)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id", err.Error())
		return
	}
	run, err := s.App.Store.GetRun(r.Context(), id)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "run not found", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid json", err.Error())
		return
	}
	hits, err := s.App.Search(r.Context(), body.Query)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "search failed", err.Error())
		return
	}
	if s.Metrics != nil {
		s.Metrics.RetrievalHits.Observe(float64(len(hits)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": apiHits(hits)})
}

func apiHits(hits []store.Chunk) []map[string]any {
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, map[string]any{
			"chunk_id": h.ID.String(),
			"path":     h.Path,
			"heading":  h.HeadingTrail,
			"lines":    []int{h.StartLine, h.EndLine},
			"score":    h.Score,
			"source":   h.Source,
			"text":     h.Text,
		})
	}
	return out
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Question string `json:"question"`
		Stream   bool   `json:"stream"`
		Debug    bool   `json:"debug"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid json", err.Error())
		return
	}
	if body.Stream {
		s.askStream(w, r, body.Question, body.Debug)
		return
	}
	res, err := s.App.Ask(r.Context(), body.Question)
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "ask failed", err.Error())
		return
	}
	if res.Abstained && s.Metrics != nil {
		s.Metrics.Abstain.Inc()
	}
	if res.InvalidCitations && s.Metrics != nil {
		s.Metrics.InvalidCitation.Inc()
	}
	payload := askPayload(r, res, body.Debug)
	writeJSON(w, http.StatusOK, payload)
}

func askPayload(r *http.Request, res app.AskResult, debug bool) map[string]any {
	payload := map[string]any{
		"answer":            res.Answer,
		"citations":         res.Citations,
		"abstained":         res.Abstained,
		"invalid_citations": res.InvalidCitations,
		"usage":             res.Usage,
		"trace_id":          r.Header.Get("X-Request-ID"),
	}
	if debug {
		payload["hits"] = apiHits(res.Hits)
	}
	return payload
}

func (s *Server) askStream(w http.ResponseWriter, r *http.Request, question string, debug bool) {
	hits, abstained, tokens, err := s.App.AskStream(r.Context(), question)
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "ask failed", err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	if abstained {
		if s.Metrics != nil {
			s.Metrics.Abstain.Inc()
		}
		res := app.AskResult{Answer: generate.AbstainMessage, Abstained: true, Citations: []generate.Citation{}, Hits: hits}
		b, _ := json.Marshal(askPayload(r, res, debug))
		_, _ = fmt.Fprintf(w, "event: done\ndata: %s\n\n", b)
		flush()
		return
	}
	var text string
	var usage provider.Usage
	for {
		select {
		case <-r.Context().Done():
			return
		case tok, ok := <-tokens:
			if !ok {
				parsed := generate.ParseCitations(text, hits)
				res := app.AskResult{Answer: parsed.Answer, Citations: parsed.Citations, InvalidCitations: parsed.InvalidCitations, Usage: usage, Hits: hits}
				if parsed.InvalidCitations && s.Metrics != nil {
					s.Metrics.InvalidCitation.Inc()
				}
				b, _ := json.Marshal(askPayload(r, res, debug))
				_, _ = fmt.Fprintf(w, "event: done\ndata: %s\n\n", b)
				flush()
				return
			}
			if tok.Err != nil {
				_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", jsonString(tok.Err.Error()))
				flush()
				return
			}
			if tok.Text != "" {
				text += tok.Text
				_, _ = fmt.Fprintf(w, "event: token\ndata: %s\n\n", jsonString(tok.Text))
				flush()
			}
			if tok.Done {
				usage = tok.Usage
			}
		}
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(map[string]string{"text": s})
	return string(b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, code int, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   "about:blank",
		"title":  title,
		"status": code,
		"detail": detail,
	})
}

func (s *Server) logReq(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if s.Log != nil {
			s.Log.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"request_id", r.Header.Get("X-Request-ID"),
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}
	})
}

func (s *Server) metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Metrics != nil {
			s.Metrics.InFlight.Inc()
			defer s.Metrics.InFlight.Dec()
		}
		start := time.Now()
		next.ServeHTTP(w, r)
		if s.Metrics != nil {
			s.Metrics.RequestDuration.WithLabelValues(r.Method, r.URL.Path, "200").Observe(time.Since(start).Seconds())
		}
	})
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			var b [8]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		r.Header.Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.Log.Error("panic", "recover", rec)
				writeProblem(w, http.StatusInternalServerError, "internal error", "panic")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) timeout(next http.Handler) http.Handler {
	d := s.App.Cfg.Server.RequestTimeout
	if d <= 0 {
		return next
	}
	timed := http.TimeoutHandler(next, d, `{"title":"timeout"}`)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Streamable HTTP MCP sessions outlive a single JSON request timeout.
		if strings.HasPrefix(r.URL.Path, "/mcp") || strings.HasPrefix(r.URL.Path, "/debug/pprof") {
			next.ServeHTTP(w, r)
			return
		}
		timed.ServeHTTP(w, r)
	})
}

func (s *Server) bodyLimit(next http.Handler) http.Handler {
	n := s.App.Cfg.Server.MaxBodyBytes
	if n <= 0 {
		n = 1 << 20
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, n)
		next.ServeHTTP(w, r)
	})
}

// HashKey returns the SHA-256 digest stored for an API key.
func HashKey(k string) []byte {
	sum := sha256.Sum256([]byte(k))
	return sum[:]
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		if !s.App.Cfg.Auth.Enabled {
			next.ServeHTTP(w, r)
			return
		}
		h := r.Header.Get("Authorization")
		key := strings.TrimPrefix(h, "Bearer ")
		if key == "" || key == h {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
			return
		}
		got := HashKey(key)
		var scopes []string
		actor := ""
		ok := false
		for i, want := range s.App.Cfg.Auth.Keys {
			if subtle.ConstantTimeCompare(got, HashKey(want)) == 1 {
				ok = true
				scopes = []string{"admin"}
				actor = fmt.Sprintf("config-%d", i)
			}
		}
		for i, sk := range s.App.Cfg.Auth.ScopedKeys {
			if subtle.ConstantTimeCompare(got, HashKey(sk.Key)) == 1 {
				ok = true
				scopes = sk.Scopes
				actor = fmt.Sprintf("scoped-%d", i)
			}
		}
		if s.App.Store != nil {
			if keys, err := s.App.Store.ListAPIKeys(r.Context()); err == nil {
				for _, stored := range keys {
					if subtle.ConstantTimeCompare(got, stored.Hash) == 1 {
						ok = true
						if stored.Name != "" {
							actor = stored.Name
						}
						if len(stored.Scopes) > 0 {
							scopes = stored.Scopes
						} else if len(scopes) == 0 {
							scopes = []string{"admin"}
						}
					}
				}
			}
		}
		if !ok {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "invalid api key")
			return
		}
		need := requiredScope(r)
		if !config.HasScope(scopes, need) {
			writeProblem(w, http.StatusForbidden, "forbidden", "api key missing "+need+" scope")
			return
		}
		if !s.limit.allow(key) {
			writeProblem(w, http.StatusTooManyRequests, "rate limited", "too many requests")
			return
		}
		if actor == "" {
			actor = "authenticated"
		}
		next.ServeHTTP(w, r.WithContext(withActor(r.Context(), actor)))
	})
}

func requiredScope(r *http.Request) string {
	path := r.URL.Path
	switch {
	case strings.HasPrefix(path, "/mcp"):
		return "read"
	case path == "/v1/search" || path == "/v1/ask" || path == "/v1/chat/completions":
		return "read"
	case path == "/v1/sources" && r.Method == http.MethodGet:
		return "read"
	case strings.HasPrefix(path, "/v1/ingest/"):
		return "read"
	case strings.HasPrefix(path, "/v1/sources"):
		return "ingest"
	default:
		return "admin"
	}
}

type rateLimiter struct {
	rps    float64
	mu     sync.Mutex
	tokens map[string]float64
	last   map[string]time.Time
}

func newRateLimiter(rps float64) *rateLimiter {
	if rps <= 0 {
		rps = 20
	}
	return &rateLimiter{rps: rps, tokens: map[string]float64{}, last: map[string]time.Time{}}
}

func (r *rateLimiter) allow(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	last := r.last[key]
	tok := r.tokens[key]
	if last.IsZero() {
		tok = r.rps
	} else {
		tok += now.Sub(last).Seconds() * r.rps
		if tok > r.rps {
			tok = r.rps
		}
	}
	r.last[key] = now
	if tok < 1 {
		r.tokens[key] = tok
		return false
	}
	r.tokens[key] = tok - 1
	return true
}

type actorCtxKey struct{}

func withActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func actorFrom(ctx context.Context) string {
	if v, ok := ctx.Value(actorCtxKey{}).(string); ok && v != "" {
		return v
	}
	return "anonymous"
}
