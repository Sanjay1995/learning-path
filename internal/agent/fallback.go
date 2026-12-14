package agent

import (
	"fmt"
	"time"

	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/path"
	"github.com/sanjay1995/learning-path/internal/profile"
)

// fallbackPlan builds a deterministic, rule-based plan straight from the
// skill graph and the user's current levels. It never depends on the LLM
// and is always available, including with no API key at all.
func fallbackPlan(g *graph.Graph, prof profile.Profile, steps []path.Step, reason string) *Plan {
	childrenInGap := childrenByParent(g, steps)

	planSteps := make([]PlanStep, 0)
	for _, st := range steps {
		for _, sk := range st.Skills {
			parent, hasParent := g.Parent(sk.ID)

			why := "no prerequisites in the skill graph: can be started right away"
			var comesAfter []string
			if hasParent {
				why = fmt.Sprintf("requires %s first, per the skill graph", parent.Name)
				comesAfter = []string{parent.Name}
			}

			planSteps = append(planSteps, PlanStep{
				Skill:           sk.Name,
				Why:             why,
				EstimatedEffort: estimateEffort(prof, parent, hasParent),
				ComesAfter:      comesAfter,
				LeadsTo:         childrenInGap[sk.ID],
			})
		}
	}

	return &Plan{
		Source:      "fallback",
		Reason:      reason,
		Summary:     fallbackSummary(reason, len(planSteps), len(steps)),
		Steps:       planSteps,
		GeneratedAt: time.Now().UTC(),
	}
}

func fallbackSummary(reason string, skillCount, stepCount int) string {
	base := fmt.Sprintf("Rule-based plan covering %d skill(s) across %d step(s), ordered by prerequisite.", skillCount, stepCount)
	switch reason {
	case ReasonNoAPIKey:
		return base + " No LLM_API_KEY was configured, so no external call was attempted."
	case ReasonTimeout:
		return base + " The LLM call timed out, so this plan was built from the graph instead."
	case ReasonHTTPError:
		return base + " The LLM call failed, so this plan was built from the graph instead."
	case ReasonInvalidResponse:
		return base + " The LLM response could not be used, so this plan was built from the graph instead."
	default:
		return base
	}
}

// childrenByParent maps a skill id in the gap to the names of the other
// missing skills that depend on it (its children that are also missing),
// so each plan step can say what it unlocks next.
func childrenByParent(g *graph.Graph, steps []path.Step) map[int][]string {
	out := make(map[int][]string)
	for _, st := range steps {
		for _, sk := range st.Skills {
			parent, ok := g.Parent(sk.ID)
			if !ok {
				continue
			}
			out[parent.ID] = append(out[parent.ID], sk.Name)
		}
	}
	return out
}

// estimateEffort is a deterministic heuristic: it assumes a user who
// already has a working level in a skill's prerequisite will pick up the
// skill itself faster than one starting cold.
func estimateEffort(prof profile.Profile, parent graph.Skill, hasParent bool) string {
	hours := 15
	switch {
	case !hasParent:
		if len(prof.Skills) == 0 {
			hours = 20
		} else {
			hours = 15
		}
	default:
		entry, known := prof.HasSkill(parent.Name)
		switch {
		case known && entry.Level >= 4:
			hours = 8
		case known && entry.Level >= 2:
			hours = 12
		case known:
			hours = 16
		default:
			hours = 20
		}
	}
	return fmt.Sprintf("%dh", hours)
}
