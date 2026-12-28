// Package api exposes the Cairn REST API, middleware, and health endpoints.
package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/mojtaba-esk/cairn/internal/app"
	"github.com/mojtaba-esk/cairn/internal/cairnmcp"
	"github.com/mojtaba-esk/cairn/internal/config"
	"github.com/mojtaba-esk/cairn/internal/generate"
	"github.com/mojtaba-esk/cairn/internal/ingest"
	"github.com/mojtaba-esk/cairn/internal/obs"
	"github.com/mojtaba-esk/cairn/internal/provider"
	"github.com/mojtaba-esk/cairn/internal/ssrf"
	"github.com/mojtaba-esk/cairn/internal/store"
)

var requestIDRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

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
		if err := syncConfigKeys(a); err != nil && log != nil {
			log.Error("api key sync failed", "err", err)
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
	s.mux.HandleFunc("GET /v1/chat", s.chatCatalog)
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
		s.logInternal(r, "readyz", err)
		writeProblem(w, http.StatusServiceUnavailable, "not ready", "not ready")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	srcs, err := s.App.Store.ListSources(r.Context())
	if err != nil {
		s.writeInternal(w, r, "list sources", err)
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
	kind, uri, err := s.normalizeHTTPSource(r, body.Kind, body.URI)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid source", err.Error())
		return
	}
	src, err := s.App.Store.UpsertSource(r.Context(), kind, uri, s.App.Embed.Fingerprint())
	if err != nil {
		s.writeInternal(w, r, "create source", err)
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
		s.writeInternal(w, r, "delete source", err)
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
		writeProblem(w, http.StatusNotFound, "source not found", "source not found")
		return
	}
	if _, _, err := s.normalizeHTTPSource(r, src.Kind, src.URI); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid source", err.Error())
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
		s.writeInternal(w, r, "create run", err)
		return
	}
	_ = s.App.Store.Audit(r.Context(), actorFrom(r.Context()), "ingest", src.URI)
	go s.runIngest(context.WithoutCancel(r.Context()), src, run, actorFrom(r.Context()))
	writeJSON(w, http.StatusAccepted, map[string]string{"run_id": run.ID.String()})
}

func (s *Server) runIngest(ctx context.Context, src store.Source, run store.IngestRun, actor string) {
	defer func() { <-s.ingestSem }()
	defer func() {
		if rec := recover(); rec != nil {
			if s.Log != nil {
				s.Log.Error("ingest panic", "recover", rec, "run_id", run.ID.String())
			}
			finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if err := s.App.Store.FinishRun(finishCtx, run.ID, "failed", "ingest panic"); err != nil && s.Log != nil {
				s.Log.Error("finish ingest run", "err", err, "run_id", run.ID.String())
			}
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	start := time.Now()
	pipe := s.App.Ingest
	pipe.Actor = actor
	var ingestErr error
	switch src.Kind {
	case "git":
		_, ingestErr = pipe.IngestGit(ctx, src.URI)
	case "dir":
		_, ingestErr = pipe.IngestPath(ctx, src.URI)
	default:
		ingestErr = fmt.Errorf("unsupported source kind")
	}
	if s.Metrics != nil {
		s.Metrics.IngestDuration.Observe(time.Since(start).Seconds())
	}
	status := "succeeded"
	msg := ""
	if ingestErr != nil {
		status = "failed"
		msg = ingestErr.Error()
		if ctx.Err() != nil {
			status = "interrupted"
			msg = "ingest timed out or was cancelled"
		}
	}
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()
	if err := s.App.Store.FinishRun(finishCtx, run.ID, status, msg); err != nil && s.Log != nil {
		s.Log.Error("finish ingest run", "err", err, "run_id", run.ID.String())
	}
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id", err.Error())
		return
	}
	run, err := s.App.Store.GetRun(r.Context(), id)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "run not found", "run not found")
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
	ctx, cancel := context.WithTimeout(r.Context(), s.searchDeadline())
	defer cancel()
	hits, err := s.App.Search(ctx, body.Query)
	if err != nil {
		s.logInternal(r, "search failed", err)
		writeProblem(w, http.StatusBadRequest, "search failed", publicAskError(err))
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
		Question string          `json:"question"`
		Stream   bool            `json:"stream"`
		Debug    bool            `json:"debug"`
		History  []generate.Turn `json:"history"`
		Provider string          `json:"provider"`
		Model    string          `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid json", err.Error())
		return
	}
	history, err := generate.NormalizeHistory(body.History)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid history", err.Error())
		return
	}
	chat, _, err := s.App.ChatFor(app.ChatChoice{Provider: body.Provider, Model: body.Model})
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid chat selection", err.Error())
		return
	}
	if body.Stream {
		s.askStream(w, r, body.Question, body.Debug, history, chat)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.askDeadline())
	defer cancel()
	res, err := s.App.AskHistoryChat(ctx, body.Question, history, chat)
	if err != nil {
		s.logInternal(r, "ask failed", err)
		writeProblem(w, http.StatusBadGateway, "ask failed", publicAskError(err))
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

func skipRequestTimeout(path string) bool {
	switch {
	case strings.HasPrefix(path, "/mcp"), strings.HasPrefix(path, "/debug/pprof"):
		return true
	case path == "/v1/ask", path == "/v1/chat/completions":
		return true
	default:
		return false
	}
}

func publicUIPath(path string) bool {
	if path == "/" || path == "/ui" {
		return true
	}
	return strings.HasPrefix(path, "/ui/") && path != "/ui/last-eval"
}

func (s *Server) chatCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.App.ListChat(r.Context()))
}

func (s *Server) askStream(w http.ResponseWriter, r *http.Request, question string, debug bool, history []generate.Turn, chat provider.Chat) {
	ctx, cancel := context.WithTimeout(r.Context(), s.askDeadline())
	defer cancel()
	stream := newSSEStream(w)
	stop := stream.keepAlive(ctx)
	defer stop()
	writeEvent := stream.event
	status, _ := json.Marshal(map[string]any{"phase": "searching", "message": "Embedding the question and searching the index"})
	writeEvent("status", string(status))

	hits, err := s.App.Search(ctx, generate.RetrievalQuery(question, history))
	if err != nil {
		s.logInternal(r, "search failed", err)
		writeEvent("error", jsonString(publicAskError(err)))
		return
	}
	if generate.ShouldAbstain(generate.AbstainQuestion(question, history), hits, s.App.Cfg.Retrieve.MinScore, s.App.Cfg.Retrieve.MinCoverage) {
		if s.Metrics != nil {
			s.Metrics.Abstain.Inc()
		}
		res := app.AskResult{Answer: generate.AbstainMessage, Abstained: true, Citations: []generate.Citation{}, Hits: hits}
		b, _ := json.Marshal(askPayload(r, res, debug))
		writeEvent("done", string(b))
		return
	}
	gen, _ := json.Marshal(map[string]any{
		"phase":   "generating",
		"message": fmt.Sprintf("Waiting for the chat model to write an answer from %d passages", len(hits)),
		"hits":    len(hits),
	})
	writeEvent("status", string(gen))
	if debug {
		hb, _ := json.Marshal(map[string]any{"hits": apiHits(hits)})
		writeEvent("retrieval", string(hb))
	}
	sys, user := generate.BuildPromptHistory(question, hits, history)
	if chat == nil {
		chat = s.App.Chat
	}
	tokens, err := chat.Generate(ctx, provider.ChatRequest{System: sys, User: user, Temperature: 0, MaxTokens: 512})
	if err != nil {
		s.logInternal(r, "ask failed", err)
		writeEvent("error", jsonString(publicAskError(err)))
		return
	}
	var text string
	var usage provider.Usage
	for {
		select {
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded {
				writeEvent("error", jsonString(publicAskError(ctx.Err())))
			}
			return
		case tok, ok := <-tokens:
			if !ok {
				parsed := generate.ParseCitations(text, hits)
				res := app.AskResult{Answer: parsed.Answer, Citations: parsed.Citations, InvalidCitations: parsed.InvalidCitations, Usage: usage, Hits: hits}
				if generate.ModelUnknown(parsed.Answer) {
					res = app.AskResult{Answer: generate.AbstainMessage, Abstained: true, Citations: []generate.Citation{}, Usage: usage, Hits: hits}
					if s.Metrics != nil {
						s.Metrics.Abstain.Inc()
					}
				} else if parsed.InvalidCitations && s.Metrics != nil {
					s.Metrics.InvalidCitation.Inc()
				}
				b, _ := json.Marshal(askPayload(r, res, debug))
				writeEvent("done", string(b))
				return
			}
			if tok.Err != nil {
				s.logInternal(r, "ask failed", tok.Err)
				writeEvent("error", jsonString(publicAskError(tok.Err)))
				return
			}
			if tok.Text != "" {
				text += tok.Text
				writeEvent("token", jsonString(tok.Text))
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
		sw := wrapStatus(w)
		next.ServeHTTP(sw, r)
		if s.Log != nil {
			s.Log.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status(),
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
		sw := wrapStatus(w)
		next.ServeHTTP(sw, r)
		if s.Metrics != nil {
			route := r.Pattern
			if route == "" {
				route = "unmatched"
			}
			s.Metrics.RequestDuration.WithLabelValues(r.Method, route, fmt.Sprintf("%d", sw.status())).Observe(time.Since(start).Seconds())
		}
	})
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !requestIDRE.MatchString(id) {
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
				if s.Log != nil {
					s.Log.Error("panic", "recover", rec)
				}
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
		// TimeoutHandler buffers the full body, which blocks SSE flushes.
		// MCP sessions and pprof also outlive a single JSON request timeout.
		if skipRequestTimeout(r.URL.Path) {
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
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || publicUIPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/metrics" && !s.App.Cfg.Auth.Enabled {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/debug/pprof") && s.App.Cfg.Obs.PprofEnabled && !s.App.Cfg.Auth.Enabled {
			writeProblem(w, http.StatusForbidden, "forbidden", "pprof requires auth.enabled")
			return
		}
		if !s.App.Cfg.Auth.Enabled {
			if !s.limit.allow("ip:" + clientIP(r)) {
				writeProblem(w, http.StatusTooManyRequests, "rate limited", "too many requests")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		key, okBearer := bearerToken(r.Header.Get("Authorization"))
		if !okBearer {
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
			stored, err := s.App.Store.LookupAPIKey(r.Context(), got)
			if err != nil && !errorsIsNoRows(err) {
				s.writeInternal(w, r, "auth lookup", err)
				return
			}
			if err == nil && subtle.ConstantTimeCompare(got, stored.Hash) == 1 {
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
		if !ok {
			writeProblem(w, http.StatusUnauthorized, "unauthorized", "invalid api key")
			return
		}
		need := requiredScope(r)
		if !config.HasScope(scopes, need) {
			writeProblem(w, http.StatusForbidden, "forbidden", "api key missing "+need+" scope")
			return
		}
		if !s.limit.allow(hex.EncodeToString(got)) {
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
	case path == "/v1/search" || path == "/v1/ask" || path == "/v1/chat" || path == "/v1/chat/completions" || path == "/ui/last-eval":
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
		r.evictLocked(now)
		return false
	}
	r.tokens[key] = tok - 1
	r.evictLocked(now)
	return true
}

func (r *rateLimiter) evictLocked(now time.Time) {
	if len(r.last) < 4096 {
		for key, last := range r.last {
			if now.Sub(last) > 10*time.Minute {
				delete(r.last, key)
				delete(r.tokens, key)
			}
		}
		return
	}
	for key, last := range r.last {
		if now.Sub(last) > time.Minute {
			delete(r.last, key)
			delete(r.tokens, key)
		}
	}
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

func syncConfigKeys(a *app.App) error {
	ctx := context.Background()
	if err := a.Store.DeleteAPIKeysWithPrefix(ctx, "config-"); err != nil {
		return err
	}
	if err := a.Store.DeleteAPIKeysWithPrefix(ctx, "scoped-"); err != nil {
		return err
	}
	for i, k := range a.Cfg.Auth.Keys {
		if err := a.Store.InsertAPIKey(ctx, fmt.Sprintf("config-%d", i), HashKey(k)); err != nil {
			return err
		}
	}
	for i, sk := range a.Cfg.Auth.ScopedKeys {
		if err := a.Store.InsertAPIKeyScoped(ctx, fmt.Sprintf("scoped-%d", i), HashKey(sk.Key), sk.Scopes); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) normalizeHTTPSource(r *http.Request, kind, uri string) (string, string, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	uri = strings.TrimSpace(uri)
	if kind == "" || uri == "" {
		return "", "", fmt.Errorf("kind and uri are required")
	}
	switch kind {
	case "git":
		guard := ssrf.Guard{AllowPrivate: s.App.Cfg.Ingest.AllowPrivate, Allowlist: s.App.Cfg.Ingest.URLAllowlist}
		if _, err := guard.CheckURL(r.Context(), uri); err != nil {
			return "", "", fmt.Errorf("git url blocked")
		}
		return kind, uri, nil
	case "dir":
		resolved, err := ingest.ConfineDir(uri, s.App.Cfg.Ingest.AllowedRoots)
		if err != nil {
			return "", "", fmt.Errorf("directory is outside ingest.allowed_roots")
		}
		return kind, resolved, nil
	default:
		return "", "", fmt.Errorf("kind must be dir or git")
	}
}

func (s *Server) writeInternal(w http.ResponseWriter, r *http.Request, title string, err error) {
	s.logInternal(r, title, err)
	writeProblem(w, http.StatusInternalServerError, title, "internal error")
}

func (s *Server) logInternal(r *http.Request, title string, err error) {
	if s.Log == nil || err == nil {
		return
	}
	s.Log.Error(title, "err", err, "request_id", r.Header.Get("X-Request-ID"))
}

func (s *Server) askDeadline() time.Duration {
	d := s.App.Cfg.Embed.Timeout + s.App.Cfg.Chat.Timeout
	if d <= 0 {
		return 3 * time.Minute
	}
	return d
}

func (s *Server) searchDeadline() time.Duration {
	if s.App.Cfg.Embed.Timeout > 0 {
		return s.App.Cfg.Embed.Timeout
	}
	return time.Minute
}

func publicClientError(err error) string {
	if err == nil {
		return "request failed"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "fingerprint mismatch"):
		return "embedding fingerprint mismatch: run cairn reindex"
	case strings.Contains(msg, "dimension"):
		return "embedding dimension mismatch: run cairn doctor"
	default:
		return "request failed"
	}
}

func publicAskError(err error) string {
	if err == nil {
		return "ask failed"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Timeout") || strings.Contains(err.Error(), "timeout") {
		return "The model did not respond in time. Stop and try again, or check the selected chat provider."
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "api key missing"):
		return msg
	case strings.Contains(msg, "unknown chat provider") || strings.Contains(msg, "invalid chat model"):
		return msg
	case strings.Contains(msg, "status 401"):
		return "The chat provider rejected the API key."
	case strings.Contains(msg, "status 402"):
		return "The chat provider account has no remaining credit."
	case strings.Contains(msg, "status 403"):
		return "The chat provider refused this model or key."
	case strings.Contains(msg, "status 429"):
		return "The chat provider rate-limited this request."
	}
	return publicClientError(err)
}

func bearerToken(h string) (string, bool) {
	scheme, token, ok := strings.Cut(strings.TrimSpace(h), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func errorsIsNoRows(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "no rows") || strings.Contains(err.Error(), "not found"))
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func wrapStatus(w http.ResponseWriter) *statusWriter {
	if sw, ok := w.(*statusWriter); ok {
		return sw
	}
	return &statusWriter{ResponseWriter: w, code: http.StatusOK}
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) status() int {
	if w.code == 0 {
		return http.StatusOK
	}
	return w.code
}
