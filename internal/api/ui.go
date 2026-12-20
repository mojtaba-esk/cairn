package api

import (
	"embed"
	"net/http"
	"os"
)

//go:embed ui/index.html
var uiFS embed.FS

func (s *Server) registerUI() {
	if s.App == nil || !s.App.Cfg.Server.UIEnabled {
		return
	}
	s.mux.HandleFunc("GET /ui", s.serveUI)
	s.mux.HandleFunc("GET /ui/last-eval", s.lastEval)
}

func (s *Server) serveUI(w http.ResponseWriter, _ *http.Request) {
	b, err := uiFS.ReadFile("ui/index.html")
	if err != nil {
		http.Error(w, "ui missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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
