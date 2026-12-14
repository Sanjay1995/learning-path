package httpapi

import (
	"sort"

	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/profile"
)

type skillRefDTO struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type gapResult struct {
	Required             []skillRefDTO `json:"required"`
	Have                 []skillRefDTO `json:"have"`
	Missing              []skillRefDTO `json:"missing"`
	UnknownTargetSkills  []string      `json:"unknown_target_skills,omitempty"`
	UnknownProfileSkills []string      `json:"unknown_profile_skills,omitempty"`
}

func sortedRefs(m map[int]graph.Skill) []skillRefDTO {
	out := make([]skillRefDTO, 0, len(m))
	for id, s := range m {
		out = append(out, skillRefDTO{ID: id, Name: s.Name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// computeGap resolves a profile's goal and current skills against the
// skill graph and returns the required, already-known, and missing sets.
func computeGap(g *graph.Graph, p profile.Profile) gapResult {
	var targetIDs []int
	var unknownTargets []string
	for _, name := range p.Goal.TargetSkills {
		sk, ok := g.Resolve(name)
		if !ok {
			unknownTargets = append(unknownTargets, name)
			continue
		}
		targetIDs = append(targetIDs, sk.ID)
	}

	required := g.RequiredSet(targetIDs)

	have := make(map[int]graph.Skill)
	var unknownProfile []string
	for _, se := range p.Skills {
		sk, ok := g.Resolve(se.Name)
		if !ok {
			unknownProfile = append(unknownProfile, se.Name)
			continue
		}
		have[sk.ID] = sk
	}

	missing := make(map[int]graph.Skill)
	for id, sk := range required {
		if _, ok := have[id]; !ok {
			missing[id] = sk
		}
	}

	haveInRequired := make(map[int]graph.Skill)
	for id := range required {
		if h, ok := have[id]; ok {
			haveInRequired[id] = h
		}
	}

	return gapResult{
		Required:             sortedRefs(required),
		Have:                 sortedRefs(haveInRequired),
		Missing:              sortedRefs(missing),
		UnknownTargetSkills:  unknownTargets,
		UnknownProfileSkills: unknownProfile,
	}
}

// missingIDs returns the gap's missing skill ids, suitable for path.BuildPath.
func (gr gapResult) missingIDs() []int {
	ids := make([]int, 0, len(gr.Missing))
	for _, s := range gr.Missing {
		ids = append(ids, s.ID)
	}
	return ids
}
