// Package path turns a set of missing skills into an ordered learning
// path: a topological sort over prerequisites, grouped into steps.
package path

import (
	"sort"

	"github.com/sanjay1995/learning-path/internal/graph"
)

// SkillRef identifies a skill by id and name.
type SkillRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Step is one group of skills that can be learned together because all of
// their prerequisites are already satisfied by earlier steps (or were
// already known).
type Step struct {
	Index  int        `json:"index"`
	Skills []SkillRef `json:"skills"`
}

// BuildPath orders the given missing skills into steps using a layered
// topological sort (Kahn's algorithm by generation): a skill is placed in
// the earliest step whose predecessor, if any, already appears in an
// earlier step or is not part of the missing set at all (because the user
// already knows it, or it has no prerequisite).
func BuildPath(g *graph.Graph, missing map[int]graph.Skill) []Step {
	remaining := make(map[int]graph.Skill, len(missing))
	for id, s := range missing {
		remaining[id] = s
	}

	var steps []Step
	for len(remaining) > 0 {
		var layerIDs []int
		for id := range remaining {
			parent, hasParent := g.Parent(id)
			if !hasParent {
				layerIDs = append(layerIDs, id)
				continue
			}
			if _, parentStillMissing := remaining[parent.ID]; !parentStillMissing {
				layerIDs = append(layerIDs, id)
			}
		}
		if len(layerIDs) == 0 {
			// Defensive: the graph is validated acyclic on load, so this
			// should not happen. Break instead of looping forever.
			break
		}

		refs := make([]SkillRef, 0, len(layerIDs))
		for _, id := range layerIDs {
			refs = append(refs, SkillRef{ID: id, Name: remaining[id].Name})
		}
		sort.Slice(refs, func(i, j int) bool { return refs[i].Name < refs[j].Name })

		steps = append(steps, Step{Index: len(steps), Skills: refs})
		for _, id := range layerIDs {
			delete(remaining, id)
		}
	}
	return steps
}

// Diff describes what changed between two learning paths.
type Diff struct {
	Added     []SkillRef      `json:"added"`
	Removed   []SkillRef      `json:"removed"`
	Reordered []ReorderedStep `json:"reordered"`
}

// ReorderedStep is a skill that appears in both paths but at a different
// step index.
type ReorderedStep struct {
	Skill    SkillRef `json:"skill"`
	OldIndex int      `json:"old_index"`
	NewIndex int      `json:"new_index"`
}

// DiffPaths compares an old and a new learning path and reports which
// skills were added, removed, or moved to a different step.
func DiffPaths(oldSteps, newSteps []Step) Diff {
	oldPos := make(map[int]int)
	oldRef := make(map[int]SkillRef)
	for _, step := range oldSteps {
		for _, sk := range step.Skills {
			oldPos[sk.ID] = step.Index
			oldRef[sk.ID] = sk
		}
	}
	newPos := make(map[int]int)
	newRef := make(map[int]SkillRef)
	for _, step := range newSteps {
		for _, sk := range step.Skills {
			newPos[sk.ID] = step.Index
			newRef[sk.ID] = sk
		}
	}

	var diff Diff
	for id, pos := range newPos {
		oldP, existed := oldPos[id]
		if !existed {
			diff.Added = append(diff.Added, newRef[id])
			continue
		}
		if oldP != pos {
			diff.Reordered = append(diff.Reordered, ReorderedStep{Skill: newRef[id], OldIndex: oldP, NewIndex: pos})
		}
	}
	for id := range oldPos {
		if _, stillThere := newPos[id]; !stillThere {
			diff.Removed = append(diff.Removed, oldRef[id])
		}
	}

	sort.Slice(diff.Added, func(i, j int) bool { return diff.Added[i].Name < diff.Added[j].Name })
	sort.Slice(diff.Removed, func(i, j int) bool { return diff.Removed[i].Name < diff.Removed[j].Name })
	sort.Slice(diff.Reordered, func(i, j int) bool { return diff.Reordered[i].Skill.Name < diff.Reordered[j].Skill.Name })

	return diff
}
