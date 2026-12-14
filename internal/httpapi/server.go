// Package httpapi exposes the service's REST API and a small HTML page.
package httpapi

import (
	"embed"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/sanjay1995/learning-path/internal/agent"
	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/profile"
)

//go:embed static/index.html
var staticFS embed.FS

// Server wires the skill graph and profile store to HTTP handlers.
type Server struct {
	graph    *graph.Graph
	store    *profile.Store
	agentCfg agent.Config
	logger   *slog.Logger
}

// New builds a Server. logger must never be used to log secret values, and
// agentCfg.APIKey (if set) must never be logged, stored, or echoed back by
// any handler.
func New(g *graph.Graph, store *profile.Store, agentCfg agent.Config, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{graph: g, store: store, agentCfg: agentCfg, logger: logger}
}

// Routes builds the HTTP handler for the whole service.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /api/skills", s.handleSkillsList)
	mux.HandleFunc("POST /api/profiles", s.handleProfileUpsert)
	mux.HandleFunc("GET /api/profiles/{id}", s.handleProfileGet)
	mux.HandleFunc("PUT /api/profiles/{id}/goal", s.handleGoalSet)
	mux.HandleFunc("POST /api/profiles/{id}/skills", s.handleSkillAdd)
	mux.HandleFunc("DELETE /api/profiles/{id}/skills/{name}", s.handleSkillRemove)
	mux.HandleFunc("GET /api/profiles/{id}/gap", s.handleGap)
	mux.HandleFunc("GET /api/profiles/{id}/path", s.handlePath)
	mux.HandleFunc("GET /api/profiles/{id}/progress", s.handleProgressGet)
	mux.HandleFunc("POST /api/profiles/{id}/progress", s.handleProgressComplete)
	mux.HandleFunc("POST /api/profiles/{id}/plan", s.handlePlan)

	return withLogging(s.logger, mux)
}

func withLogging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.Info("request", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "page not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// writeJSON writes v as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
