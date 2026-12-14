package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/sanjay1995/learning-path/internal/profile"
)

type profileWithGapDTO struct {
	Profile profileDTO `json:"profile"`
	Gap     gapResult  `json:"gap"`
}

func (s *Server) respondWithGap(w http.ResponseWriter, status int, p profile.Profile) {
	writeJSON(w, status, profileWithGapDTO{
		Profile: toProfileDTO(p),
		Gap:     computeGap(s.graph, p),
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
	s.respondWithGap(w, http.StatusOK, p)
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
	s.respondWithGap(w, http.StatusOK, p)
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
	s.respondWithGap(w, http.StatusOK, p)
}
