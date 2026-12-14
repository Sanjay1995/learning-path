package httpapi

import (
	"net/http"

	"github.com/sanjay1995/learning-path/internal/agent"
	"github.com/sanjay1995/learning-path/internal/path"
)

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	gap := computeGap(s.graph, p)
	steps := path.BuildPath(s.graph, missingMap(s.graph, gap))

	plan := agent.GeneratePlan(r.Context(), s.agentCfg, s.graph, p, steps)
	writeJSON(w, http.StatusOK, plan)
}
