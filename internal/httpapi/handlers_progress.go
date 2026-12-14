package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/sanjay1995/learning-path/internal/path"
	"github.com/sanjay1995/learning-path/internal/profile"
)

// completedSkillLevel is the proficiency level recorded when a step is
// marked done. It reflects "just finished learning this," not mastery; the
// user can raise it later with a normal add-skill call.
const completedSkillLevel = 2

type progressStatusDTO struct {
	Done               bool       `json:"done"`
	RemainingSteps     int        `json:"remaining_steps"`
	TotalMissingSkills int        `json:"total_missing_skills"`
	NextStep           *path.Step `json:"next_step,omitempty"`
}

func statusFor(steps []path.Step) progressStatusDTO {
	total := 0
	for _, st := range steps {
		total += len(st.Skills)
	}
	status := progressStatusDTO{
		Done:               len(steps) == 0,
		RemainingSteps:     len(steps),
		TotalMissingSkills: total,
	}
	if len(steps) > 0 {
		status.NextStep = &steps[0]
	}
	return status
}

func (s *Server) handleProgressGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	gap := computeGap(s.graph, p)
	steps := path.BuildPath(s.graph, missingMap(s.graph, gap))
	writeJSON(w, http.StatusOK, statusFor(steps))
}

type progressCompleteRequest struct {
	StepIndex int `json:"step_index"`
}

type progressCompleteResponse struct {
	CompletedStep path.Step         `json:"completed_step"`
	Status        progressStatusDTO `json:"status"`
	Changes       path.Diff         `json:"changes"`
	Gap           gapResult         `json:"gap"`
}

// handleProgressComplete marks every skill in one step as acquired, then
// recomputes the gap and path and reports what changed as a result
// (because learning a skill can unblock or reshuffle later steps).
func (s *Server) handleProgressComplete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req progressCompleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	p, err := s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}

	gap := computeGap(s.graph, p)
	currentPath := path.BuildPath(s.graph, missingMap(s.graph, gap))
	if req.StepIndex < 0 || req.StepIndex >= len(currentPath) {
		writeError(w, http.StatusBadRequest, "step_index is out of range for the current path")
		return
	}
	completedStep := currentPath[req.StepIndex]

	for _, sk := range completedStep.Skills {
		if _, err := s.store.AddSkill(id, profile.SkillEntry{Name: sk.Name, Level: completedSkillLevel, Years: 0}); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to record completed skill")
			return
		}
	}

	p, err = s.store.Get(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload profile")
		return
	}
	newGap := computeGap(s.graph, p)
	newPath := path.BuildPath(s.graph, missingMap(s.graph, newGap))
	oldPath := fromProfilePathSteps(p.LastPath)
	changes := path.DiffPaths(oldPath, newPath)

	if err := s.store.SetLastPath(id, toProfilePathSteps(newPath)); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist path baseline")
		return
	}

	writeJSON(w, http.StatusOK, progressCompleteResponse{
		CompletedStep: completedStep,
		Status:        statusFor(newPath),
		Changes:       changes,
		Gap:           newGap,
	})
}
