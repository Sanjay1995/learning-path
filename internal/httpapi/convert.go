package httpapi

import (
	"github.com/sanjay1995/learning-path/internal/path"
	"github.com/sanjay1995/learning-path/internal/profile"
)

// toProfilePathSteps converts the in-memory path shape to the denormalized
// shape persisted on a profile.
func toProfilePathSteps(steps []path.Step) []profile.PathStep {
	out := make([]profile.PathStep, len(steps))
	for i, st := range steps {
		skills := make([]profile.PathSkill, len(st.Skills))
		for j, sk := range st.Skills {
			skills[j] = profile.PathSkill{ID: sk.ID, Name: sk.Name}
		}
		out[i] = profile.PathStep{Index: st.Index, Skills: skills}
	}
	return out
}

// fromProfilePathSteps converts a profile's persisted path baseline back
// into the in-memory path shape used for diffing.
func fromProfilePathSteps(steps []profile.PathStep) []path.Step {
	out := make([]path.Step, len(steps))
	for i, st := range steps {
		skills := make([]path.SkillRef, len(st.Skills))
		for j, sk := range st.Skills {
			skills[j] = path.SkillRef{ID: sk.ID, Name: sk.Name}
		}
		out[i] = path.Step{Index: st.Index, Skills: skills}
	}
	return out
}
