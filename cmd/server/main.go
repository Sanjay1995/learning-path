// Command server runs the learning path HTTP service.
package main

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/sanjay1995/learning-path/internal/agent"
	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/httpapi"
	"github.com/sanjay1995/learning-path/internal/profile"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	skillsPath := envOr("SKILLS_FILE", "skills.json")
	g, err := graph.Load(skillsPath)
	if err != nil {
		logger.Error("failed to load skill graph", "path", skillsPath, "error", err)
		os.Exit(1)
	}

	profilesPath := envOr("DATA_FILE", "data/profiles.json")
	store, err := profile.NewStore(profilesPath)
	if err != nil {
		logger.Error("failed to load profile store", "path", profilesPath, "error", err)
		os.Exit(1)
	}

	agentCfg := agent.ConfigFromEnv()
	srv := httpapi.New(g, store, agentCfg, logger)

	addr := envOr("ADDR", ":8080")
	mode := "fallback only (no LLM_API_KEY set)"
	if agentCfg.APIKey != "" {
		mode = "LLM enabled with fallback on failure"
	}
	logger.Info("learning path service listening", "addr", addr, "agent_mode", mode)
	if err := http.ListenAndServe(addr, srv.Routes()); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
