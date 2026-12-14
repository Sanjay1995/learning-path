package path

import (
	"reflect"
	"testing"

	"github.com/sanjay1995/learning-path/internal/graph"
)

func intp(i int) *int { return &i }

// buildGraph: SQL(1) -> PostgreSQL(2); JavaScript(3) -> Node.js(4) -> Next.js(5); Docker(6) standalone.
func buildGraph(t *testing.T) *graph.Graph {
	t.Helper()
	g, err := graph.New([]graph.Skill{
		{ID: 1, Name: "SQL"},
		{ID: 2, Name: "PostgreSQL", ParentID: intp(1)},
		{ID: 3, Name: "JavaScript"},
		{ID: 4, Name: "Node.js", ParentID: intp(3)},
		{ID: 5, Name: "Next.js", ParentID: intp(4)},
		{ID: 6, Name: "Docker"},
	})
	if err != nil {
		t.Fatalf("build graph: %v", err)
	}
	return g
}

func stepNames(steps []Step) [][]string {
	out := make([][]string, len(steps))
	for i, st := range steps {
		names := make([]string, len(st.Skills))
		for j, sk := range st.Skills {
			names[j] = sk.Name
		}
		out[i] = names
	}
	return out
}

func missingByIDs(g *graph.Graph, ids []int) map[int]graph.Skill {
	m := make(map[int]graph.Skill)
	for _, id := range ids {
		if s, ok := g.Get(id); ok {
			m[id] = s
		}
	}
	return m
}

func TestBuildPath(t *testing.T) {
	g := buildGraph(t)

	cases := []struct {
		name    string
		missing []int
		want    [][]string
	}{
		{
			name:    "single chain of three orders root first",
			missing: []int{5, 4, 3},
			want:    [][]string{{"JavaScript"}, {"Node.js"}, {"Next.js"}},
		},
		{
			name:    "already-known prerequisite is not required to unblock",
			missing: []int{4, 5},
			want:    [][]string{{"Node.js"}, {"Next.js"}},
		},
		{
			name:    "independent chains interleave by layer",
			missing: []int{1, 2, 3, 4},
			want:    [][]string{{"JavaScript", "SQL"}, {"Node.js", "PostgreSQL"}},
		},
		{
			name:    "standalone skill with no prerequisite is step one",
			missing: []int{6},
			want:    [][]string{{"Docker"}},
		},
		{
			name:    "empty gap produces no steps",
			missing: []int{},
			want:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steps := BuildPath(g, missingByIDs(g, tc.missing))
			got := stepNames(steps)
			if len(got) == 0 {
				got = nil
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("BuildPath(%v) = %v, want %v", tc.missing, got, tc.want)
			}
		})
	}
}

func TestDiffPaths(t *testing.T) {
	ref := func(id int, name string) SkillRef { return SkillRef{ID: id, Name: name} }

	cases := []struct {
		name          string
		old, new      []Step
		wantAdded     []SkillRef
		wantRemoved   []SkillRef
		wantReordered []ReorderedStep
	}{
		{
			name: "identical paths have no changes",
			old:  []Step{{Index: 0, Skills: []SkillRef{ref(1, "SQL")}}},
			new:  []Step{{Index: 0, Skills: []SkillRef{ref(1, "SQL")}}},
		},
		{
			name: "new skill appears as added",
			old:  []Step{{Index: 0, Skills: []SkillRef{ref(1, "SQL")}}},
			new: []Step{
				{Index: 0, Skills: []SkillRef{ref(1, "SQL")}},
				{Index: 1, Skills: []SkillRef{ref(2, "PostgreSQL")}},
			},
			wantAdded: []SkillRef{ref(2, "PostgreSQL")},
		},
		{
			name: "dropped skill appears as removed",
			old: []Step{
				{Index: 0, Skills: []SkillRef{ref(1, "SQL")}},
				{Index: 1, Skills: []SkillRef{ref(2, "PostgreSQL")}},
			},
			new:         []Step{{Index: 0, Skills: []SkillRef{ref(1, "SQL")}}},
			wantRemoved: []SkillRef{ref(2, "PostgreSQL")},
		},
		{
			name: "skill moved to a different step is reordered",
			old: []Step{
				{Index: 0, Skills: []SkillRef{ref(1, "SQL")}},
				{Index: 1, Skills: []SkillRef{ref(2, "PostgreSQL")}},
			},
			new: []Step{
				{Index: 0, Skills: []SkillRef{ref(2, "PostgreSQL"), ref(1, "SQL")}},
			},
			wantReordered: []ReorderedStep{{Skill: ref(2, "PostgreSQL"), OldIndex: 1, NewIndex: 0}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diff := DiffPaths(tc.old, tc.new)
			if !reflect.DeepEqual(diff.Added, tc.wantAdded) {
				t.Errorf("Added = %v, want %v", diff.Added, tc.wantAdded)
			}
			if !reflect.DeepEqual(diff.Removed, tc.wantRemoved) {
				t.Errorf("Removed = %v, want %v", diff.Removed, tc.wantRemoved)
			}
			if !reflect.DeepEqual(diff.Reordered, tc.wantReordered) {
				t.Errorf("Reordered = %v, want %v", diff.Reordered, tc.wantReordered)
			}
		})
	}
}
