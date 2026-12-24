package api

import (
	"embed"
	"net/http"
	"os"
)

//go:embed ui/index.html ui/app.css ui/app.js
var uiFS embed.FS

func (s *Server) registerUI() {
	if s.App == nil || !s.App.Cfg.Server.UIEnabled {
		return
	}
	s.mux.HandleFunc("GET /{$}", s.redirectUI)
	s.mux.HandleFunc("GET /ui", s.serveUI)
	s.mux.HandleFunc("GET /ui/app.css", s.serveUICSS)
	s.mux.HandleFunc("GET /ui/app.js", s.serveUIJS)
	s.mux.HandleFunc("GET /ui/last-eval", s.lastEval)
}

func (s *Server) redirectUI(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/ui", http.StatusFound)
}

func (s *Server) serveUI(w http.ResponseWriter, _ *http.Request) {
	writeEmbeddedUI(w, "ui/index.html", "text/html; charset=utf-8")
}

func (s *Server) serveUICSS(w http.ResponseWriter, _ *http.Request) {
	writeEmbeddedUI(w, "ui/app.css", "text/css; charset=utf-8")
}

func (s *Server) serveUIJS(w http.ResponseWriter, _ *http.Request) {
	writeEmbeddedUI(w, "ui/app.js", "text/javascript; charset=utf-8")
}

func writeEmbeddedUI(w http.ResponseWriter, name, contentType string) {
	var b []byte
	var err error
	switch name {
	case "ui/index.html":
		b, err = uiFS.ReadFile("ui/index.html")
	case "ui/app.css":
		b, err = uiFS.ReadFile("ui/app.css")
	case "ui/app.js":
		b, err = uiFS.ReadFile("ui/app.js")
	default:
		http.Error(w, "ui missing", http.StatusInternalServerError)
		return
	}
	if err != nil {
		http.Error(w, "ui missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self'; img-src 'self' data:; frame-ancestors 'none'")
	_, _ = w.Write(b)
}

func (s *Server) lastEval(w http.ResponseWriter, _ *http.Request) {
	b, err := os.ReadFile("eval/runs/latest.json")
	if err != nil {
		writeProblem(w, http.StatusNotFound, "no eval run", "run cairn eval run first; expected eval/runs/latest.json")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
