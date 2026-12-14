// Command server runs the learning path HTTP service.
package main

import (
	"log/slog"
	"net/http"
	"os"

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

	srv := httpapi.New(g, store, logger)

	addr := envOr("ADDR", ":8080")
	logger.Info("learning path service listening", "addr", addr)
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
