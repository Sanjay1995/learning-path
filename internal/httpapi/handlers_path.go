package httpapi

import (
	"net/http"

	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/path"
)

// missingMap re-resolves a gap's missing skill ids against the graph, so
// path.BuildPath has the map shape it expects.
func missingMap(g *graph.Graph, gap gapResult) map[int]graph.Skill {
	out := make(map[int]graph.Skill, len(gap.Missing))
	for _, ref := range gap.Missing {
		if s, ok := g.Get(ref.ID); ok {
			out[ref.ID] = s
		}
	}
	return out
}

func (s *Server) handlePath(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	gap := computeGap(s.graph, p)
	steps := path.BuildPath(s.graph, missingMap(s.graph, gap))
	if steps == nil {
		steps = []path.Step{}
	}
	writeJSON(w, http.StatusOK, steps)
}
