// Package graph loads the skill graph (skills with prerequisites) and
// answers prerequisite queries over it.
package graph

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Skill is one node in the skill graph. ParentID, when set, is the
// prerequisite that must be learned before this skill.
type Skill struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"`
}

// CycleError is returned when the skill graph contains a prerequisite cycle.
type CycleError struct {
	SkillID int
}

func (e *CycleError) Error() string {
	return fmt.Sprintf("skill graph: prerequisite cycle detected at skill id %d", e.SkillID)
}

// Graph is a read-only, validated view over a set of skills.
type Graph struct {
	skills map[int]Skill
	byName map[string]int
}

// Load reads a skill graph from a JSON file and validates it.
func Load(path string) (*Graph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("graph: read %s: %w", path, err)
	}
	var skills []Skill
	if err := json.Unmarshal(data, &skills); err != nil {
		return nil, fmt.Errorf("graph: parse %s: %w", path, err)
	}
	return New(skills)
}

// New builds a Graph from an in-memory skill list and validates it.
func New(skills []Skill) (*Graph, error) {
	g := &Graph{
		skills: make(map[int]Skill, len(skills)),
		byName: make(map[string]int, len(skills)),
	}
	for _, s := range skills {
		g.skills[s.ID] = s
		g.byName[strings.ToLower(s.Name)] = s.ID
	}
	if err := g.checkCycles(); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *Graph) checkCycles() error {
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	status := make(map[int]int, len(g.skills))

	var visit func(id int) error
	visit = func(id int) error {
		switch status[id] {
		case done:
			return nil
		case visiting:
			return &CycleError{SkillID: id}
		}
		status[id] = visiting
		if s, ok := g.skills[id]; ok && s.ParentID != nil {
			if _, exists := g.skills[*s.ParentID]; exists {
				if err := visit(*s.ParentID); err != nil {
					return err
				}
			}
		}
		status[id] = done
		return nil
	}

	ids := make([]int, 0, len(g.skills))
	for id := range g.skills {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

// Get returns the skill with the given id.
func (g *Graph) Get(id int) (Skill, bool) {
	s, ok := g.skills[id]
	return s, ok
}

// Resolve looks up a skill by name, case-insensitively.
func (g *Graph) Resolve(name string) (Skill, bool) {
	id, ok := g.byName[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Skill{}, false
	}
	return g.skills[id], true
}

// Parent returns the prerequisite skill of id, if any.
func (g *Graph) Parent(id int) (Skill, bool) {
	s, ok := g.skills[id]
	if !ok || s.ParentID == nil {
		return Skill{}, false
	}
	p, ok := g.skills[*s.ParentID]
	return p, ok
}

// Ancestors returns the prerequisite chain of id, root-first, excluding id
// itself.
func (g *Graph) Ancestors(id int) []Skill {
	var chain []Skill
	seen := map[int]bool{id: true}
	cur, ok := g.skills[id]
	for ok && cur.ParentID != nil {
		pid := *cur.ParentID
		if seen[pid] {
			break
		}
		seen[pid] = true
		p, exists := g.skills[pid]
		if !exists {
			break
		}
		chain = append(chain, p)
		cur = p
	}
	// reverse so the root prerequisite comes first
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

// RequiredSet returns the union of each target skill and all of its
// transitive prerequisites, keyed by skill id.
func (g *Graph) RequiredSet(targetIDs []int) map[int]Skill {
	required := make(map[int]Skill)
	for _, id := range targetIDs {
		s, ok := g.skills[id]
		if !ok {
			continue
		}
		required[id] = s
		for _, a := range g.Ancestors(id) {
			required[a.ID] = a
		}
	}
	return required
}

// All returns every skill in the graph, sorted by name.
func (g *Graph) All() []Skill {
	out := make([]Skill, 0, len(g.skills))
	for _, s := range g.skills {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
