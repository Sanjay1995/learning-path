package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/sanjay1995/learning-path/internal/path"
	"github.com/sanjay1995/learning-path/internal/profile"
)

type recomputeResponse struct {
	Profile profileDTO  `json:"profile"`
	Gap     gapResult   `json:"gap"`
	Path    []path.Step `json:"path"`
	Changes path.Diff   `json:"changes"`
}

// respondWithRecompute recomputes the gap and learning path for p,
// compares the new path against the profile's previously stored path
// baseline, persists the new baseline, and writes everything (including
// what changed) as the response. Every handler that can change the gap
// (goal updates, skill add/remove, step completion) uses this so callers
// always see what moved.
func (s *Server) respondWithRecompute(w http.ResponseWriter, status int, p profile.Profile) {
	gap := computeGap(s.graph, p)
	newPath := path.BuildPath(s.graph, missingMap(s.graph, gap))
	oldPath := fromProfilePathSteps(p.LastPath)
	changes := path.DiffPaths(oldPath, newPath)

	if err := s.store.SetLastPath(p.ID, toProfilePathSteps(newPath)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist path baseline")
		return
	}

	if newPath == nil {
		newPath = []path.Step{}
	}
	writeJSON(w, status, recomputeResponse{
		Profile: toProfileDTO(p),
		Gap:     gap,
		Path:    newPath,
		Changes: changes,
	})
}

func (s *Server) handleGap(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	writeJSON(w, http.StatusOK, computeGap(s.graph, p))
}

type skillAddRequest struct {
	Name  string  `json:"name"`
	Level int     `json:"level"`
	Years float64 `json:"years"`
}

func (s *Server) handleSkillAdd(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req skillAddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	p, err := s.store.AddSkill(id, profile.SkillEntry{Name: req.Name, Level: req.Level, Years: req.Years})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.respondWithRecompute(w, http.StatusOK, p)
}

func (s *Server) handleSkillRemove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := r.PathValue("name")
	p, err := s.store.RemoveSkill(id, name)
	if err != nil {
		if errors.Is(err, profile.ErrNotFound) {
			writeError(w, http.StatusNotFound, "profile or skill not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.respondWithRecompute(w, http.StatusOK, p)
}

func (s *Server) handleGoalSet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var goal profile.Goal
	if err := json.NewDecoder(r.Body).Decode(&goal); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	p, err := s.store.SetGoal(id, goal)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.respondWithRecompute(w, http.StatusOK, p)
}
