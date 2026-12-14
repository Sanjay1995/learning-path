package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/sanjay1995/learning-path/internal/profile"
)

type skillDTO struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id,omitempty"`
}

func (s *Server) handleSkillsList(w http.ResponseWriter, r *http.Request) {
	skills := s.graph.All()
	out := make([]skillDTO, 0, len(skills))
	for _, sk := range skills {
		out = append(out, skillDTO{ID: sk.ID, Name: sk.Name, ParentID: sk.ParentID})
	}
	writeJSON(w, http.StatusOK, out)
}

type profileUpsertRequest struct {
	ID     string               `json:"id"`
	Skills []profile.SkillEntry `json:"skills"`
	Goal   profile.Goal         `json:"goal"`
}

type profileDTO struct {
	ID     string               `json:"id"`
	Skills []profile.SkillEntry `json:"skills"`
	Goal   profile.Goal         `json:"goal"`
}

func toProfileDTO(p profile.Profile) profileDTO {
	skills := p.Skills
	if skills == nil {
		skills = []profile.SkillEntry{}
	}
	targets := p.Goal.TargetSkills
	if targets == nil {
		targets = []string{}
	}
	p.Goal.TargetSkills = targets
	return profileDTO{ID: p.ID, Skills: skills, Goal: p.Goal}
}

func (s *Server) handleProfileUpsert(w http.ResponseWriter, r *http.Request) {
	var req profileUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.ID == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	p, err := s.store.Upsert(req.ID, req.Skills, req.Goal)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toProfileDTO(p))
}

func (s *Server) handleProfileGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	writeJSON(w, http.StatusOK, toProfileDTO(p))
}
